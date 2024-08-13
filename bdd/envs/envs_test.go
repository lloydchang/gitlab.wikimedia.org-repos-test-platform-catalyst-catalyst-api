package envs

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"helm.sh/helm/v3/pkg/release"
	time2 "helm.sh/helm/v3/pkg/time"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd/mocks"
	"go.uber.org/mock/gomock"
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

				BeforeEach(func() {
					rc = bdd.Clients[client]
					rcNoAuth = bdd.Clients[bdd.NoAuth]
					envName = "BDD-Env-" + uniqueId()

					res = createEnvironment(rc, envName)
					bdd.ExtractBody(res, &env)
					envId = int(env["id"].(float64))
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
					Eventually(func() string {
						envId = int(env["id"].(float64))
						res, err = rc.Get(fmt.Sprintf("/environments/%d", envId))
						Expect(err).ShouldNot(HaveOccurred())

						bdd.ExtractBody(res, &env)
						return env["status"].(string)
					}).
						WithTimeout(10 * time.Second).
						WithPolling(2 * time.Second).
						Should(Equal("running"))

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Post("/environments", nil)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))
				})

				It("GET /environments/:id", func() {
					By("should return the correct details for the environment")
					res, err := rc.Get(fmt.Sprintf("/environments/%d", envId))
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
					mockPodLogs(envName)

					By("should return the expected pod logs")
					res, err := rc.Get(fmt.Sprintf("/environments/%d/logs", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusOK))

					var rlogs []map[string]any
					bdd.ExtractBody(res, &rlogs)
					Expect(len(rlogs)).To(BeNumerically("==", 1))
					Expect(rlogs[0]).To(HaveKeyWithValue("pod", "logsRes"))

					By("unauthenticated calls should be rejected")
					res, err = rcNoAuth.Get(fmt.Sprintf("/environments/%d/logs", envId))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("access rights should be correct")
					switch client {
					case bdd.User:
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

				It("GET /environments", func() {
					res = createEnvironment(bdd.Clients[bdd.User2], "BDD-Env-"+uniqueId())
					bdd.ExtractBody(res, &env)
					envUser2Id := int(env["id"].(float64))

					switch client {
					case bdd.User:
						By("user should see only their own environments")
						res = createEnvironment(bdd.Clients[bdd.Admin], "BDD-Env-"+uniqueId())

						res, err := rc.Get("/environments")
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
						res = createEnvironment(bdd.Clients[bdd.User], "BDD-Env-"+uniqueId())
						bdd.ExtractBody(res, &env)
						envUserId := int(env["id"].(float64))

						res, err := rc.Get("/environments")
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
					mocks.HelmClientMock.EXPECT().DeleteRelease(envReleaseMatcher(envName)).
						Return(nil, nil)

					By("should delete the environment")
					res, err := rc.Delete(fmt.Sprintf("/environments/%d", envId))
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
						res = createEnvironment(rc, envName)
						bdd.ExtractBody(res, &env)
						envId := int(env["id"].(float64))

						mocks.HelmClientMock.EXPECT().DeleteRelease(envReleaseMatcher(envName)).
							Return(nil, nil)

						rcAdmin := bdd.Clients[bdd.Admin]
						res, err = rcAdmin.Delete(fmt.Sprintf("/environments/%d", envId))
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					case bdd.Admin:
						res = createEnvironment(rc, "BDD-Env-"+uniqueId())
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
			},
			Entry("when the client is an admin", bdd.Admin),
			Entry("when the client is a user", bdd.User),
		)
	})
})

func createEnvironment(rc *bdd.RestClient, envName string) *http.Response {
	mockEnvCreation(envName)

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

func mockEnvCreation(envName string) {
	// In the future we can add some adapter code to inject gomega matchers as custom gomock matchers
	mocks.HelmClientMock.EXPECT().DeployChart(gomock.Cond(func(arg any) bool {
		if env, ok := arg.(*model.Environment); ok {
			return env.Name == envName
		} else {
			return false
		}
	}))

	mocks.HelmClientMock.EXPECT().GetRelease(envReleaseMatcher(envName), true).
		DoAndReturn(func(relName string, _ bool) (*release.Release, error) {
			return &release.Release{
					Name: relName,
					Info: &release.Info{
						FirstDeployed: time2.Time{},
						LastDeployed:  time2.Time{},
						Deleted:       time2.Time{},
						Description:   "",
						Status:        release.StatusDeployed,
						Notes:         "",
						Resources:     map[string][]runtime.Object{},
					},
					Chart:     nil,
					Config:    nil,
					Manifest:  "",
					Hooks:     nil,
					Version:   0,
					Namespace: "",
					Labels:    nil,
				},
				nil
		})

	mocks.HelmClientMock.EXPECT().GetDeployments(envReleaseMatcher(envName)).Return(
		[]*model.Object{
			{
				ObjImpl: map[string]any{
					"status": map[string]interface{}{
						"replicas":          1,
						"availableReplicas": 1,
					},
				},
			},
		},
		nil,
	)
}

func mockPodLogs(envName string) {
	mocks.HelmClientMock.EXPECT().GetDeployments(envReleaseMatcher(envName)).Return(
		[]*model.Object{
			{
				ObjImpl: map[string]any{
					"spec": map[string]any{
						"selector": map[string]any{
							"matchLabels": map[string]any{"pod": "selector"},
						},
					},
				},
			},
		},
		nil,
	).AnyTimes()
	pod := v1.Pod{}
	mocks.K8sClientMock.EXPECT().GetPods("pod=selector").Return(
		&v1.PodList{
			Items: []v1.Pod{pod},
		},
		nil,
	).AnyTimes()
	logs := kubernetes.PodLogs{
		Pod:        "logsRes",
		Containers: nil,
	}
	mocks.K8sClientMock.EXPECT().GetLogs(&pod).Return(
		[]kubernetes.PodLogs{logs},
		nil,
	).AnyTimes()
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
