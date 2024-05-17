package kubernetes

import (
	"bufio"
	"context"
	"os"
	"os/user"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	v1 "k8s.io/api/core/v1"
	clientset "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

type PodLogs struct {
	Pod        string     `json:"pod"`
	Containers string     `json:"containers"`
	Container  string     `json:"container"`
	Logs       []LogEntry `json:"logs"`
}

type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Log       string `json:"log"`
}

func ParseContainerContents(clientset *clientset.Clientset, env *model.Environment, namespace string, pods *v1.PodList, logs []PodLogs) ([]PodLogs, error) {
	for _, pod := range pods.Items {
		if strings.Contains(pod.Name, env.Name) {
			for _, container := range append(pod.Spec.InitContainers, pod.Spec.Containers...) {
				podLogs, err := clientset.CoreV1().Pods(namespace).GetLogs(pod.Name, &v1.PodLogOptions{Container: container.Name, Timestamps: true}).Stream(context.Background())
				if err != nil {
					return nil, err
				}
				defer podLogs.Close()

				scanner := bufio.NewScanner(podLogs)
				var containerLogs []LogEntry
				for scanner.Scan() {
					line := scanner.Text()
					// Split the line into timestamp and log message
					parts := strings.SplitN(line, " ", 2)
					if len(parts) == 2 {
						containerLogs = append(containerLogs, LogEntry{Timestamp: parts[0], Log: parts[1]})
					}
				}
				if err := scanner.Err(); err != nil {
					return nil, err
				}
				if len(containerLogs) > 0 {
					logs = append(logs, PodLogs{Pod: pod.Name, Container: container.Name, Logs: containerLogs})
				}
			}
		}

	}

	return logs, nil
}

func GetClientDetails() (client *clientset.Clientset, namespace string) {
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
