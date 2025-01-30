package kubernetes

import (
	"bytes"
	"context"
	"io"
	"time"

	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/kubectl/pkg/scheme"

	"github.com/go-errors/errors"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/utils"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

// Wrapper around the K8s client to allow for mocking during testing

type KubeClientWrapper interface {
	InjectClient(client *kubernetes.Clientset)
	EnsureNamespace()
	GetPods(namespace string, options metav1.ListOptions) (*corev1.PodList, error)
	StreamPodLogs(namespace string, podName string, options *corev1.PodLogOptions) (io.ReadCloser, error)
	// TODO: The deployment info can already be gathered from the Helm release, this is not needed
	GetDeployment(namespace string, deployName string) (*appsv1.Deployment, error)
	RestartDeployment(namespace string, deploymentName string) error
	ExecCmd(namespace string, podName string, cmd []string) error
}

type KubeWrapperImp struct {
	client *kubernetes.Clientset
}

func NewKubeWrapper(kubeConfig string) KubeClientWrapper {
	config, err := clientcmd.BuildConfigFromFlags("", kubeConfig)
	utils.HandleError(err)
	kubeClient, err := kubernetes.NewForConfig(config)
	utils.HandleError(err)

	kubeClientWrapper := &KubeWrapperImp{}
	kubeClientWrapper.InjectClient(kubeClient)
	kubeClientWrapper.EnsureNamespace()

	return kubeClientWrapper
}

func (wi *KubeWrapperImp) InjectClient(client *kubernetes.Clientset) {
	if wi.client == nil {
		wi.client = client
	}
}

func (wi *KubeWrapperImp) EnsureNamespace() {
	_, err := wi.client.CoreV1().Namespaces().Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		nsSpec := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}
		_, err = wi.client.CoreV1().Namespaces().Create(context.TODO(), nsSpec, metav1.CreateOptions{})
		if err != nil {
			utils.HandleError(err)
		}
	}
}

func (wi *KubeWrapperImp) StreamPodLogs(
	namespace string,
	podName string,
	options *corev1.PodLogOptions,
) (io.ReadCloser, error) {
	stream, err := wi.client.CoreV1().Pods(namespace).GetLogs(podName, options).Stream(context.Background())
	if err != nil {
		return nil, errors.New(err)
	}
	return stream, nil
}

func (wi *KubeWrapperImp) GetPods(namespace string, options metav1.ListOptions) (*corev1.PodList, error) {
	pods, err := wi.client.CoreV1().Pods(namespace).List(context.TODO(), options)
	if err != nil {
		return nil, errors.New(err)
	}
	return pods, nil
}

func (wi *KubeWrapperImp) GetDeployment(namespace string, deployName string) (*appsv1.Deployment, error) {
	deploy, err := wi.client.AppsV1().Deployments(namespace).Get(context.Background(), deployName, metav1.GetOptions{})
	if err != nil {
		return nil, errors.New(err)
	}
	return deploy, nil
}

func (wi *KubeWrapperImp) RestartDeployment(namespace string, deployName string) error {
	deploy, err := wi.client.AppsV1().Deployments(namespace).Get(context.Background(), deployName, metav1.GetOptions{})
	if err != nil {
		return errors.New(err)
	}

	if deploy.Spec.Template.ObjectMeta.Annotations == nil {
		deploy.Spec.Template.ObjectMeta.Annotations = make(map[string]string)
	}
	deploy.Spec.Template.ObjectMeta.Annotations["kubectl.kubernetes.io/restartedAt"] = time.Now().Format(time.RFC3339)

	_, err = wi.client.AppsV1().Deployments(namespace).Update(context.Background(), deploy, metav1.UpdateOptions{})
	if err != nil {
		return errors.New(err)
	}
	return nil
}

func (wi *KubeWrapperImp) ExecCmd(namespace string, podName string, cmd []string) error {
	kubeCfg := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{},
	)
	restCfg, err := kubeCfg.ClientConfig()
	if err != nil {
		return errors.New(err)
	}
	request := wi.client.CoreV1().RESTClient().
		Post().
		Namespace(namespace).
		Resource("pods").
		Name(podName).
		SubResource("exec").
		VersionedParams(&v1.PodExecOptions{
			Container: "mw-fpm",
			Command:   cmd,
			Stdin:     false,
			Stdout:    true,
			Stderr:    true,
			TTY:       true,
		}, scheme.ParameterCodec)

	exec, err := remotecommand.NewSPDYExecutor(restCfg, "POST", request.URL())
	if err != nil {
		return errors.New(err)
	}
	buf := &bytes.Buffer{}
	errBuf := &bytes.Buffer{}
	err = exec.StreamWithContext(context.Background(), remotecommand.StreamOptions{
		Stdout: buf,
		Stderr: errBuf,
	})
	if err != nil {
		return errors.New(err)
	}

	//log.Println(buf.String())
	//log.Println(errBuf.String())

	return nil
}
