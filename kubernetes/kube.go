package kubernetes

import (
	"bufio"
	"context"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-errors/errors"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/utils"
	app1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type PodLogs struct {
	Pod        string          `json:"pod"`
	Containers []ContainerLogs `json:"containers"`
}

type ContainerLogs struct {
	Name string     `json:"name"`
	Logs []LogEntry `json:"logs"`
}

type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Log       string `json:"log"`
}

type KubernetesClient struct {
	kubeWrapper KubeClientWrapper
}

func NewKubernetesClient(kubeWrapper KubeClientWrapper) *KubernetesClient {
	client := &KubernetesClient{
		kubeWrapper: kubeWrapper,
	}
	return client
}

func (kc *KubernetesClient) GetDeployment(name string) (*app1.Deployment, error) {
	return kc.kubeWrapper.GetDeployment(namespace, name, metav1.GetOptions{})
}

func (kc *KubernetesClient) GetPods(labelSelector string) (*v1.PodList, error) {
	pods, err := kc.kubeWrapper.GetPods(namespace, metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		return nil, err
	}
	return pods, nil
}

func (kc *KubernetesClient) StreamContainerLogs(
	podName string,
	containerName string,
	logChan chan ContainerLogs,
	errChan chan error,
) {
	logsReader, err := kc.getContainerLogsReader(podName, containerName, true)
	if logsReader != nil {
		defer logsReader.Close()
	}
	if err != nil {
		errChan <- err
		return
	}

	formatContainerLogs(logsReader, containerName, logChan, errChan)
}

func (kc *KubernetesClient) GetLogs(pod *v1.Pod) (*PodLogs, error) {
	var containerLogs []ContainerLogs
	var startedContainers []string
	for _, contStatuses := range append(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses...) {
		if *contStatuses.Started {
			startedContainers = append(startedContainers, contStatuses.Name)
		}
	}

	for _, container := range append(pod.Spec.InitContainers, pod.Spec.Containers...) {
		if !slices.Contains(startedContainers, container.Name) {
			continue
		}
		logs, err := kc.getContainerLogs(pod.Name, container.Name)
		if err != nil {
			return nil, err
		}
		containerLogs = append(containerLogs, logs...)
	}
	return &PodLogs{
		Pod:        pod.Name,
		Containers: containerLogs,
	}, nil
}

func (kc *KubernetesClient) GetEvents(options metav1.ListOptions) (*v1.EventList, error) {
	return kc.kubeWrapper.GetEvents(namespace, options)
}

func (kc *KubernetesClient) getContainerLogs(podName string, containerName string) ([]ContainerLogs, error) {
	logsReader, err := kc.getContainerLogsReader(podName, containerName, false)
	if logsReader != nil {
		defer logsReader.Close()
	}
	if err != nil {
		return nil, err
	}

	var logs []ContainerLogs
	errChan := make(chan error)
	logChan := make(chan ContainerLogs)
	doneChan := make(chan string)
	go func() {
		formatContainerLogs(logsReader, containerName, logChan, errChan)
		doneChan <- "done"
	}()

	for {
		select {
		case err := <-errChan:
			return nil, err
		case containerLogs, ok := <-logChan:
			if !ok {
				return logs, nil
			}
			logs = append(logs, containerLogs)
		case _ = <-doneChan:
			return logs, nil
		}
	}
}

func (kc *KubernetesClient) getContainerLogsReader(
	podName string,
	containerName string,
	stream bool,
) (io.ReadCloser, error) {
	timeoutSecs, err := strconv.Atoi(utils.GetEnv("CONTAINER_LOGS_TIMEOUT", "120"))
	if err != nil {
		return nil, errors.New(err)
	}
	timeoutDuration := time.Duration(timeoutSecs) * time.Second
	timeout, cancel := context.WithTimeout(context.Background(), timeoutDuration)
	defer cancel()

loop:
	for {
		pod, err := kc.kubeWrapper.GetPod(namespace, podName, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}

		select {
		case <-timeout.Done():
			return nil, catalystError.ContainerNotStarted{Err: errors.Errorf(
				"container '%s' in pod '%s' not started after waiting for '%d' seconds",
				containerName,
				podName,
				int(timeoutDuration.Seconds()),
			)}
		default:
			for _, contStatus := range append(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses...) {
				if contStatus.Name == containerName {
					if contStatus.State.Terminated != nil || *contStatus.Started {
						break loop
					}
				}
			}
			time.Sleep(5 * time.Second)
		}
	}

	podLogOptions := v1.PodLogOptions{
		Container:  containerName,
		Follow:     stream,
		Timestamps: true,
	}
	return kc.kubeWrapper.GetPodLogs(namespace, podName, &podLogOptions)
}

func formatContainerLogs(
	logsReader io.ReadCloser,
	containerName string,
	logChan chan ContainerLogs,
	errChan chan error,
) {
	scanner := bufio.NewScanner(logsReader)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, " ", 2)
		if len(parts) == 2 {
			logChan <- ContainerLogs{Name: containerName, Logs: []LogEntry{{Timestamp: parts[0], Log: parts[1]}}}
		}
	}
	if err := scanner.Err(); err != nil {
		errChan <- err
	}
}
