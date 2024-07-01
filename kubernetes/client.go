package kubernetes

import (
	"bufio"
	"context"
	"io"
	"slices"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientset "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const namespace = "cat-env"

type KubernetesClient interface {
	GetContainerLogs(env *model.Environment, logs []PodLogs) ([]PodLogs, error)
	SetUpNamespace()
}

type DefaultKubernetesClient struct {
	clientset *clientset.Clientset
	namespace string
}

type PodLogs struct {
	Pod        string         `json:"pod"`
	Containers []PodContainer `json:"containers"`
}

type PodContainer struct {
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
	return client
}

func (kc *DefaultKubernetesClient) SetUpNamespace() {
	nsSpec := &v1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}
	_, err := kc.clientset.CoreV1().Namespaces().Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		_, err = kc.clientset.CoreV1().Namespaces().Create(context.TODO(), nsSpec, metav1.CreateOptions{})
		if err != nil {
			utils.HandleError(err)
		}
	}
}

func (kc *DefaultKubernetesClient) GetContainerLogs(env *model.Environment, logs []PodLogs) ([]PodLogs, error) {
	pods, err := getPods(kc.clientset, kc.namespace)
	if err != nil {
		return nil, err
	}
	for _, pod := range pods.Items {
		var readyContainers []string
		for _, contStatuses := range pod.Status.ContainerStatuses {
			if contStatuses.Ready {
				readyContainers = append(readyContainers, contStatuses.Name)
			}
		}
		if strings.Contains(pod.Name, env.ReleaseName) {
			for _, container := range append(pod.Spec.InitContainers, pod.Spec.Containers...) {
				if !slices.Contains(readyContainers, container.Name) {
					continue
				}
				podLogs, err := kc.clientset.CoreV1().Pods(kc.namespace).GetLogs(pod.Name, &v1.PodLogOptions{Container: container.Name, Timestamps: true}).Stream(context.Background())
				if err != nil {
					return nil, err
				}
				defer podLogs.Close()
				logs, err = formatPodlogs(podLogs, logs, pod, container)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return logs, nil
}

func getPods(client *clientset.Clientset, namespace string) (*v1.PodList, error) {
	pods, err := client.CoreV1().Pods(namespace).List(context.TODO(), metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return pods, err
}

func formatPodlogs(podLogs io.ReadCloser, logs []PodLogs, pod v1.Pod, container v1.Container) ([]PodLogs, error) {
	scanner := bufio.NewScanner(podLogs)
	var containerLogs []LogEntry
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, " ", 2)
		if len(parts) == 2 {
			containerLogs = append(containerLogs, LogEntry{Timestamp: parts[0], Log: parts[1]})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(containerLogs) > 0 {
		podFound := false
		for i, pl := range logs {
			if pl.Pod == pod.Name {
				logs[i].Containers = append(logs[i].Containers, PodContainer{Name: container.Name, Logs: containerLogs})
				podFound = true
				break
			}
		}
		if !podFound {
			logs = append(logs, PodLogs{
				Pod: pod.Name,
				Containers: []PodContainer{
					{Name: container.Name, Logs: containerLogs},
				},
			})
		}
	}
	return logs, nil
}
