package envs

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-errors/errors"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd/mocks"
	"go.uber.org/mock/gomock"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/release"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

var mc *gomock.Controller

func TestEnvs(t *testing.T) {
	RegisterFailHandler(Fail)
	mc = gomock.NewController(t)
	RunSpecs(t, "Environments Suite")
}

var _ = BeforeSuite(func() {
	bdd.DefaultSuiteSetup(mc)
})

var _ = Describe("Testing environments", Label("Envs"), func() {
	Context(`catalyst API is running"`, func() {
		var rc *bdd.RestClient
		var rcNoAuth *bdd.RestClient
		var res *http.Response
		var err error
		var envName string

		DescribeTableSubtree(
			"calling environment endpoints for different clients",
			func(client bdd.Client) {
				var env map[string]any
				var envId int
				var releaseName string

				BeforeEach(func() {
					rc = bdd.Clients[client]
					rcNoAuth = bdd.Clients[bdd.NoAuth]
					envName = "BDD-Env-" + uniqueId()

					res = createDefaultEnvironment(rc, envName)
					bdd.ExtractBody(res, &env)
					envId = int(env["id"].(float64))
					releaseName = env["releaseName"].(string)
				})

				It("POST /environments", func() {
					By("should return the details for the newly created environment")
					Expect(env).To(SatisfyAll(
						HaveKeyWithValue("name", envName),
						HaveKeyWithValue("chartName", "mediawiki"),
						HaveKeyWithValue("status", "starting"),
						HaveKey("values"),
					))
					values := env["values"]
					Expect(values).To(HaveKeyWithValue(
						"mediawikiCore",
						map[string]any{"ingress": "test.catalyst-qte.wmcloud.org"},
					))

					By("eventually the environment is running")
					waitForEnvRunning(rc, env)

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Post("/environments", nil)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))
				})

				It("GET /environments/:id", func() {
					By("should return the correct details for the environment")
					res, err = rc.Get(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusOK))

					bdd.ExtractBody(res, &env)
					Expect(env).To(SatisfyAll(
						HaveKeyWithValue("name", envName),
						HaveKeyWithValue("chartName", "mediawiki"),
						Or(
							HaveKeyWithValue("status", "starting"),
							HaveKeyWithValue("status", "running"),
						),
						HaveKey("values"),
					))
					values := env["values"]
					Expect(values).To(HaveKeyWithValue(
						"mediawikiCore",
						map[string]any{"ingress": "test.catalyst-qte.wmcloud.org"},
					))

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Get(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("access rights should be correct")
					switch client {
					case bdd.User:
						rcAdmin := bdd.Clients[bdd.Admin]
						res, err = rcAdmin.Get(fmt.Sprintf("/environments/%d", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					case bdd.Admin:
						rcUser := bdd.Clients[bdd.User]
						res, err = rcUser.Get(fmt.Sprintf("/environments/%d", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusForbidden))
					default:
						Fail("Unexpected client. This should not have happened")
					}
				})

				It("GET /environments/:id/logs", func() {
					// Our mocks library is not very flexible, so we need this. Make sure mock
					// expectations are consumed before further adding expectations, or else things
					// can go boom
					waitForEnvRunning(rc, env)

					By("should return the expected pod logs")
					mockPodLogs(envName)

					res, err = rc.Get(fmt.Sprintf("/environments/%d/logs", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusOK))

					var rlogs []map[string]any
					bdd.ExtractBody(res, &rlogs)
					Expect(len(rlogs)).To(BeNumerically("==", 1))
					Expect(rlogs[0]).To(HaveKeyWithValue("pod", "logsPod"))

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Get(fmt.Sprintf("/environments/%d/logs", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("access rights should be correct")
					switch client {
					case bdd.User:
						mockPodLogs(envName)

						rcAdmin := bdd.Clients[bdd.Admin]
						res, err = rcAdmin.Get(fmt.Sprintf("/environments/%d/logs", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					case bdd.Admin:
						rcUser := bdd.Clients[bdd.User]
						res, err = rcUser.Get(fmt.Sprintf("/environments/%d/logs", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusForbidden))
					default:
						Fail("Unexpected client. This should not have happened")
					}
				})

				It("GET /environments/:id/logs?stream=logsPod/logsCont", func() {
					doRequest := func() {
						res, err := rc.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont", envId))
						Expect(err).ShouldNot(HaveOccurred())
						defer res.Body.Close()
						scanner := bufio.NewScanner(res.Body)
						Eventually(func() string {
							scanner.Scan()
							line := scanner.Text()
							return line
						}).
							WithTimeout(10 * time.Second).
							WithPolling(2 * time.Second).
							Should(Equal("data:{\"name\":\"logsCont\",\"logs\":[{\"timestamp\":\"timestamp\",\"log\":\"text\"}]}"))
					}

					By("eventually all logs are streamed")
					mockPodLogsStream(releaseName, false, 1)
					doRequest()

					By("logs from terminated containers are also returned")
					mockPodLogsStream(releaseName, true, 1)
					doRequest()

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("access rights should be correct")
					switch client {
					case bdd.User:
						mockPodLogsStream(releaseName, false, 1)

						rcAdmin := bdd.Clients[bdd.Admin]
						res, err = rcAdmin.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					case bdd.Admin:
						rcUser := bdd.Clients[bdd.User]
						res, err = rcUser.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusForbidden))
					default:
						Fail("Unexpected client. This should not have happened")
					}
				})

				It("GET /environments/:id/logs?stream=logsPod/logsCont&stream=logsPod/logsCont2", func() {
					By("logs from multiple containers are streamed")
					mockPodLogsStream(releaseName, false, 2)
					res, err := rc.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont&stream=logsPod/logsCont2", envId))
					Expect(err).ShouldNot(HaveOccurred())
					defer res.Body.Close()
					scanner := bufio.NewScanner(res.Body)
					var logs []string
					Eventually(func() []string {
						scanner.Scan()
						logs = append(logs, scanner.Text())
						return logs
					}).
						WithTimeout(10 * time.Second).
						WithPolling(2 * time.Second).
						Should(ContainElements(
							"data:{\"name\":\"logsCont\",\"logs\":[{\"timestamp\":\"timestamp\",\"log\":\"text\"}]}",
							"data:{\"name\":\"logsCont2\",\"logs\":[{\"timestamp\":\"timestamp\",\"log\":\"text\"}]}",
						))

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont&stream=logsPod/logsCont2", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("access rights should be correct")
					switch client {
					case bdd.User:
						mockPodLogsStream(releaseName, false, 2)

						rcAdmin := bdd.Clients[bdd.Admin]
						res, err = rcAdmin.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont&stream=logsPod/logsCont2", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					case bdd.Admin:
						rcUser := bdd.Clients[bdd.User]
						res, err = rcUser.Get(fmt.Sprintf("/environments/%d/logs?stream=logsPod/logsCont&stream=logsPod/logsCont2", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusForbidden))
					default:
						Fail("Unexpected client. This should not have happened")
					}
				})

				It("GET /environments", func() {
					res = createDefaultEnvironment(bdd.Clients[bdd.User2], "BDD-Env-"+uniqueId())
					bdd.ExtractBody(res, &env)
					envUser2Id := int(env["id"].(float64))

					switch client {
					case bdd.User:
						By("user should see only their own environments")
						res = createDefaultEnvironment(bdd.Clients[bdd.Admin], "BDD-Env-"+uniqueId())

						res, err = rc.Get("/environments")
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))

						var envs []map[string]any
						bdd.ExtractBody(res, &envs)
						// Note we don't clean the DB between tests, so we can see more than one env
						// here
						Expect(len(envs)).To(BeNumerically(">=", 1))
						var envIds []int
						for _, env := range envs {
							envIds = append(envIds, int(env["id"].(float64)))
						}
						Expect(envIds).To(ContainElement(envId))
						Expect(envIds).To(Not(ContainElement(envUser2Id)))

					case bdd.Admin:
						By("admin should see all environments")
						res = createDefaultEnvironment(bdd.Clients[bdd.User], "BDD-Env-"+uniqueId())
						bdd.ExtractBody(res, &env)
						envUserId := int(env["id"].(float64))

						res, err = rc.Get("/environments")
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))

						var envs []map[string]any
						bdd.ExtractBody(res, &envs)
						// Note we don't clean the DB between tests, so we can see more than three envs
						// here
						Expect(len(envs)).To(BeNumerically(">=", 3))
						var envIds []int
						for _, env := range envs {
							envIds = append(envIds, int(env["id"].(float64)))
						}
						Expect(envIds).To(ContainElements(envId, envUserId, envUser2Id))

					default:
						Fail("Unexpected client. This should not have happened")
					}

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Get("/environments")
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))
				})

				It("DELETE /environments/:id", func() {
					// Our mocks library is not very flexible, so we need this. Make sure mock
					// expectations are consumed before further adding expectations, or else things
					// can go boom
					waitForEnvRunning(rc, env)

					By("should delete the environment")
					mockEnvDeletion(envName)

					res, err = rc.Delete(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusOK))

					res, err = rc.Get(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusGone))

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Delete(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("access rights should be correct")
					switch client {
					case bdd.User:
						envName = "BDD-Env-" + uniqueId()
						res = createDefaultEnvironment(rc, envName)
						bdd.ExtractBody(res, &env)
						envId := int(env["id"].(float64))

						waitForEnvRunning(rc, env)
						mockEnvDeletion(envName)

						rcAdmin := bdd.Clients[bdd.Admin]
						res, err = rcAdmin.Delete(fmt.Sprintf("/environments/%d", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					case bdd.Admin:
						res = createDefaultEnvironment(rc, "BDD-Env-"+uniqueId())
						bdd.ExtractBody(res, &env)
						envId := int(env["id"].(float64))

						rcUser := bdd.Clients[bdd.User]
						res, err = rcUser.Delete(fmt.Sprintf("/environments/%d", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusForbidden))
					default:
						Fail("Unexpected client. This should not have happened")
					}
				})

				// T379366
				It("DELETE /environments/:id during env creation", func() {
					//  Wait for default env to be created so we can continue mocking
					waitForEnvRunning(rc, env)

					By("should succeed even during env creation")
					envName = "BDD-Env-" + uniqueId()
					delay := 3
					res = createEnvironment(rc, envName, &delay)
					bdd.ExtractBody(res, &env)
					envId := int(env["id"].(float64))

					mockEnvDeletion(envName)
					res, err = rc.Delete(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusOK))

					By("env should remain deleted")
					time.Sleep(2 * time.Second)
					res, err = rc.Get(fmt.Sprintf("/environments/%d", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusGone))
				})
			},
			Entry("when the client is an admin", bdd.Admin),
			Entry("when the client is a user", bdd.User),
		)
	})
})

func createDefaultEnvironment(rc *bdd.RestClient, envName string) *http.Response {
	return createEnvironment(rc, envName, nil)
}

func createEnvironment(rc *bdd.RestClient, envName string, delay *int) *http.Response {
	mockEnvCreation(envName, delay)

	body := map[string]any{
		"name":      envName,
		"chartName": "mediawiki",
		"values": map[string]any{
			"mediawikiCore": map[string]any{
				"ingress": "test.catalyst-qte.wmcloud.org",
			},
		},
	}
	res, err := rc.Post("/environments", body)
	Expect(err).ShouldNot(HaveOccurred())
	Expect(res).To(HaveHTTPStatus(http.StatusAccepted))

	return res
}

func waitForEnvRunning(rc *bdd.RestClient, env map[string]any) {
	Eventually(func() string {
		envId := int(env["id"].(float64))
		res, err := rc.Get(fmt.Sprintf("/environments/%d", envId))
		Expect(err).ShouldNot(HaveOccurred())

		bdd.ExtractBody(res, &env)
		return env["status"].(string)
	}).
		WithTimeout(10 * time.Second).
		WithPolling(2 * time.Second).
		Should(Equal("running"))
}

//////////////////
// In the various mocking functions below, note that besides returning the values expected by the
// production code, the recorded calls also ensure mocks are called with expected parameters
//////////////////

func mockEnvCreation(envName string, delay *int) {
	//In the future we can add some adapter code to inject gomega matchers as custom gomock matchers
	mocks.HelmWrapperMock.EXPECT().GetRelease(
		envReleaseMatcher(envName),
		gomock.Any(),
	).Return(nil, errors.New("rel does not exist"))

	mocks.HelmWrapperMock.EXPECT().InstallRelease(
		envReleaseMatcher(envName),
		gomock.Cond(func(arg any) bool {
			if chrt, ok := arg.(*chart.Chart); ok {
				return chrt.Name() == "mediawiki"
			} else {
				return false
			}
		}),
		gomock.Cond(func(arg any) bool {
			if values, ok := arg.(map[string]any); ok {
				if mwCore, ok := values["mediawikiCore"].(map[string]any); ok {
					return mwCore["ingress"] == "test.catalyst-qte.wmcloud.org"
				} else {
					return false
				}
			} else {
				return false
			}
		}),
	).DoAndReturn(func(relName string, _ *chart.Chart, _ map[string]any) (*release.Release, error) {
		return &release.Release{Name: relName}, nil
	})

	mocks.HelmWrapperMock.EXPECT().GetRelease(
		envReleaseMatcher(envName),
		true,
	).DoAndReturn(func(relName string, _ bool) (*release.Release, error) {
		return &release.Release{
				Name: relName,
				Info: &release.Info{
					Status: release.StatusDeployed,
				},
			},
			nil
	})

	mocks.HelmWrapperMock.EXPECT().GetRelease(
		envReleaseMatcher(envName),
		true,
	).DoAndReturn(func(relName string, _ bool) (*release.Release, error) {
		if delay != nil {
			time.Sleep(time.Duration(*delay) * time.Second)
		}

		return &release.Release{
				Name: relName,
				Info: &release.Info{
					Resources: map[string][]runtime.Object{
						"deployment": {&unstructured.Unstructured{
							Object: map[string]any{
								"status": map[string]any{
									"replicas":          1,
									"availableReplicas": 1,
								},
							},
						}},
					},
				},
			},
			nil
	})
}

func mockPodLogsStream(releaseName string, isTerminated bool, numContainers int) {
	var startedStatus = true
	var terminatedState v1.ContainerStateTerminated
	if isTerminated {
		terminatedState = v1.ContainerStateTerminated{}
	}

	pod := v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "logsPod",
		},
		Status: v1.PodStatus{
			ContainerStatuses: []v1.ContainerStatus{
				{
					Name:    "logsCont",
					Ready:   true,
					Started: &startedStatus,
					State: v1.ContainerState{
						Terminated: &terminatedState,
					},
				},
				{
					Name:    "logsCont2",
					Ready:   true,
					Started: &startedStatus,
					State: v1.ContainerState{
						Terminated: &terminatedState,
					},
				},
			},
		},
		Spec: v1.PodSpec{
			Containers: []v1.Container{
				{
					Name: "logsCont",
				},
				{
					Name: "logsCont2",
				},
			},
		},
	}
	mocks.KubeWrapperMock.EXPECT().GetPods("cat-env", metav1.ListOptions{
		LabelSelector: "app=" + releaseName + "-logsPod",
	}).Return(
		&v1.PodList{
			Items: []v1.Pod{pod},
		},
		nil,
	).Times(numContainers)

	mocks.KubeWrapperMock.EXPECT().StreamPodLogs(
		"cat-env", "logsPod", gomock.Any(),
	).DoAndReturn(func(namespace, podName string, options *v1.PodLogOptions) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader([]byte("timestamp text"))),
			nil
	}).Times(numContainers)
}

func mockPodLogs(envName string) {
	mocks.HelmWrapperMock.EXPECT().GetRelease(
		envReleaseMatcher(envName),
		true,
	).DoAndReturn(func(relName string, _ bool) (*release.Release, error) {
		return &release.Release{
				Name: relName,
				Info: &release.Info{
					Resources: map[string][]runtime.Object{
						"deployment": {&unstructured.Unstructured{
							Object: map[string]any{
								"spec": map[string]any{
									"selector": map[string]any{
										"matchLabels": map[string]any{"pod": "selector"},
									},
								},
							},
						}},
					},
				},
			},
			nil
	})

	pod := v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "logsPod",
		},
		Status: v1.PodStatus{
			ContainerStatuses: []v1.ContainerStatus{
				{
					Name:  "logsCont",
					Ready: true,
				},
			},
		},
		Spec: v1.PodSpec{
			Containers: []v1.Container{
				{
					Name: "logsCont",
				},
			},
		},
	}
	mocks.KubeWrapperMock.EXPECT().GetPods("cat-env", metav1.ListOptions{
		LabelSelector: "pod=selector",
	}).Return(
		&v1.PodList{
			Items: []v1.Pod{pod},
		},
		nil,
	)

	mocks.KubeWrapperMock.EXPECT().StreamPodLogs(
		"cat-env", "logsPod", gomock.Any(),
	).Return(
		io.NopCloser(bytes.NewReader([]byte("timestamp text"))),
		nil,
	)
}

func mockEnvDeletion(envName string) {
	mocks.HelmWrapperMock.EXPECT().GetRelease(envReleaseMatcher(envName), gomock.Any()).
		Return(nil, nil)
	mocks.HelmWrapperMock.EXPECT().UninstallRelease(envReleaseMatcher(envName))
}

func envReleaseMatcher(envName string) gomock.Matcher {
	return gomock.Cond(func(arg any) bool {
		if releaseName, ok := arg.(string); ok {
			return strings.HasPrefix(releaseName, envName)
		} else {
			return false
		}
	})
}
func uniqueId() string {
	return fmt.Sprintf("%d", GinkgoRandomSeed()+time.Now().UnixNano())
}
