package kubernetes

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientset "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const namespace = "cat-env"

type KubernetesClient interface {
	StreamContainerLogs(pod *v1.Pod, containerName string, logChan chan PodContainerLogs) error
	GetPod(releaseName string, appName string) (*v1.Pod, error)
	GetPods(labelSelector string) (*v1.PodList, error)
	GetLogs(pod *v1.Pod) ([]PodLogs, error)
}

type DefaultKubernetesClient struct {
	clientset *clientset.Clientset
	namespace string
}

type PodLogs struct {
	Pod        string             `json:"pod"`
	Containers []PodContainerLogs `json:"containers"`
}

type PodContainerLogs struct {
	Name string     `json:"name"`
	Logs []LogEntry `json:"logs"`
}

type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Log       string `json:"log"`
}

func NewKubernetesClient(kubeconfig string) KubernetesClient {
	client := &DefaultKubernetesClient{}
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	utils.HandleError(err)

	client.clientset, err = clientset.NewForConfig(config)
	utils.HandleError(err)

	client.namespace = namespace
	client.setUpNamespace()

	return client
}

func (kc *DefaultKubernetesClient) PodLogStream(pod *v1.Pod, containerName string, follow bool) (io.ReadCloser, error) {
	var podLogOptions v1.PodLogOptions

	podLogOptions = v1.PodLogOptions{
		Container:  containerName,
		Follow:     follow,
		Timestamps: true,
	}

	podLogRequest := kc.clientset.CoreV1().
		Pods(kc.namespace).
		GetLogs(pod.Name, &podLogOptions)

	return podLogRequest.Stream(context.TODO())
}

func (kc *DefaultKubernetesClient) StreamContainerLogs(pod *v1.Pod, containerName string, logChan chan PodContainerLogs) error {
	stream, err := kc.PodLogStream(pod, containerName, true)
	if err != nil {
		if strings.Contains(err.Error(), "PodInitializing") {
			return catalystError.PodInitializing{Err: err}
		} else {
			return err
		}
	}
	defer stream.Close()

	err = formatContainerLogs(stream, containerName, logChan)
	if err != nil {
		return err
	}

	return nil
}

func (kc *DefaultKubernetesClient) GetPod(releaseName string, appName string) (*v1.Pod, error) {
	var appPod *v1.Pod
	pods, err := kc.GetPods("app=" + releaseName)
	if err != nil {
		return nil, err
	}

	for _, pod := range pods.Items {
		if strings.Contains(pod.Name, appName+"-") {
			appPod = &pod
			break
		}
	}

	if appPod == nil {
		return nil, catalystError.UnknownPod{Err: fmt.Errorf("could not find pod '%s' for environment '%s'", appName, releaseName)}
	}

	return appPod, err
}

func (kc *DefaultKubernetesClient) GetPods(labelSelector string) (*v1.PodList, error) {
	pods, err := kc.clientset.CoreV1().Pods(kc.namespace).List(context.TODO(), metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		return nil, err
	}
	return pods, err
}

func (kc *DefaultKubernetesClient) GetLogs(pod *v1.Pod) ([]PodLogs, error) {
	var logs []PodLogs
	var err error
	var readyContainers []string
	for _, contStatuses := range append(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses...) {
		if contStatuses.Ready {
			readyContainers = append(readyContainers, contStatuses.Name)
		}
	}

	for _, container := range append(pod.Spec.InitContainers, pod.Spec.Containers...) {
		logs, err = func() ([]PodLogs, error) {
			if !slices.Contains(readyContainers, container.Name) {
				return logs, nil
			}
			podLogs, err := kc.PodLogStream(pod, container.Name, false)
			if err != nil {
				return nil, err
			}
			defer podLogs.Close()
			logs, err = formatPodlogs(podLogs, container.Name, logs, pod)
			if err != nil {
				return nil, err
			}
			return logs, nil
		}()
		if err != nil {
			return nil, err
		}

	}

	return logs, nil
}

func (kc *DefaultKubernetesClient) setUpNamespace() {
	_, err := kc.clientset.CoreV1().Namespaces().Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		nsSpec := &v1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}
		_, err = kc.clientset.CoreV1().Namespaces().Create(context.TODO(), nsSpec, metav1.CreateOptions{})
		if err != nil {
			utils.HandleError(err)
		}
	}
}

func formatContainerLogs(logStream io.ReadCloser, containerName string, logChan chan PodContainerLogs) error {
	scanner := bufio.NewScanner(logStream)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, " ", 2)
		if len(parts) == 2 {
			logChan <- PodContainerLogs{Name: containerName, Logs: []LogEntry{{Timestamp: parts[0], Log: parts[1]}}}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return nil
}

func formatPodlogs(podLogs io.ReadCloser, containerName string, logs []PodLogs, pod *v1.Pod) ([]PodLogs, error) {
	logChan := make(chan PodContainerLogs)
	errChan := make(chan error)

	go func() {
		err := formatContainerLogs(podLogs, containerName, logChan)
		if err != nil {
			errChan <- err
			return
		}
		close(errChan)
		close(logChan)
	}()

	for {
		select {
		case err := <-errChan:
			if err != nil {
				return nil, err
			}
		case containerLogs, ok := <-logChan:
			if !ok {
				return logs, nil
			}
			podFound := false
			for i, pl := range logs {
				if pl.Pod == pod.Name {
					logs[i].Containers = append(logs[i].Containers, containerLogs)
					podFound = true
					break
				}
			}
			if !podFound {
				logs = append(logs, PodLogs{
					Pod:        pod.Name,
					Containers: []PodContainerLogs{containerLogs},
				})
			}
		}
	}

}
