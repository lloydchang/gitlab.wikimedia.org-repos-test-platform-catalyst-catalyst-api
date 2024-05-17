package kubernetes

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/user"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientset "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

type KubernetesClient struct {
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

func NewClient() (client *clientset.Clientset, namespace string) {
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		usr, _ := user.Current()
		kubeconfig = utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
	}
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		panic(err.Error())
	}

	client, err = clientset.NewForConfig(config)
	if err != nil {
		panic(err.Error())
	}
	namespace = "default"
	return client, namespace
}

func GetContainerLogs(env *model.Environment, logs []PodLogs) ([]PodLogs, error) {
	kubernetesClient := new(KubernetesClient)
	kubernetesClient.clientset, kubernetesClient.namespace = NewClient()
	pods, err := getPods(kubernetesClient.clientset, kubernetesClient.namespace)
	if err != nil {
		return nil, err
	}
	for _, pod := range pods.Items {
		if strings.Contains(pod.Name, env.Name) {
			for _, container := range append(pod.Spec.InitContainers, pod.Spec.Containers...) {
				podLogs, err := kubernetesClient.clientset.CoreV1().Pods(kubernetesClient.namespace).GetLogs(pod.Name, &v1.PodLogOptions{Container: container.Name, Timestamps: true}).Stream(context.Background())
				if err != nil {
					return nil, err
				}
				defer podLogs.Close()
				logs, err = formatPodlogs(podLogs, logs, pod, container)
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
