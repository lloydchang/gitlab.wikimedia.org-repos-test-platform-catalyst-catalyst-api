package envs

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd/mocks"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"go.uber.org/mock/gomock"
	"helm.sh/helm/v3/pkg/release"
	time2 "helm.sh/helm/v3/pkg/time"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

var mc *gomock.Controller

func TestEnvs(t *testing.T) {
	RegisterFailHandler(Fail)
	mc = gomock.NewController(t)
	RunSpecs(t, "Environments Suite")
}

var helmClientMock *mocks.MockHelmClient
var k8sClientMock *mocks.MockKubernetesClient

var _ = BeforeSuite(func() {
	helmClientMock = mocks.NewMockHelmClient(mc)
	k8sClientMock = mocks.NewMockKubernetesClient(mc)
	bdd.StartUpApi(GinkgoParallelProcess(), helmClientMock, k8sClientMock, func() {})
})

type obj map[string]any

var _ = Describe("Testing environments", Label("Envs"), func() {
	Context(`catalyst API is running"`, func() {
		var res *http.Response
		var err error
		var envName string
		When("we create a new environment", func() {
			BeforeEach(func() {
				envName = fmt.Sprintf("BDD-Env-%d", GinkgoRandomSeed())
				setUpMocks(envName)

				body := obj{
					"name":      envName,
					"chartName": "mediawiki",
					"values": obj{
						"mediawikiCore": obj{
							"ingress": "test.catalyst-qte.wmcloud.org",
						},
					},
				}
				res, err = bdd.ApiPost("/environments", body)
				Expect(err).ShouldNot(HaveOccurred())
			})
			It(`should return the details for the newly created environment"`, func() {
				Expect(res).To(HaveHTTPStatus(http.StatusAccepted))

				By("the initial response should show the environment is starting")
				var newEnv map[string]any
				bdd.ExtractBody(res, &newEnv)
				Expect(newEnv).To(SatisfyAll(
					HaveKeyWithValue("name", envName),
					HaveKeyWithValue("chartName", "mediawiki"),
					HaveKeyWithValue("status", "starting"),
					HaveKey("values"),
				))
				values := newEnv["values"]
				Expect(values).To(HaveKeyWithValue(
					"mediawikiCore",
					map[string]any{"ingress": "test.catalyst-qte.wmcloud.org"},
				))

				By("eventually the environment is running")
				Eventually(func() string {
					res, err = bdd.ApiGet(fmt.Sprintf("/environments/%g", newEnv["id"]))
					Expect(err).ShouldNot(HaveOccurred())

					var updatedEnv map[string]any
					bdd.ExtractBody(res, &updatedEnv)
					return updatedEnv["status"].(string)
				}).
					WithTimeout(6 * time.Second).
					WithPolling(2 * time.Second).
					Should(Equal("running"))
			})
		})
	})
})

func setUpMocks(envName string) {
	// In the future we can add some adapter code to inject gomega matchers as custom gomock matchers

	helmClientMock.EXPECT().DeployChart(gomock.Cond(func(arg any) bool {
		if env, ok := arg.(*model.Environment); ok {
			return env.Name == envName
		} else {
			return false
		}
	}))

	helmClientMock.EXPECT().GetRelease(gomock.Cond(func(arg any) bool {
		if releaseName, ok := arg.(string); ok {
			return strings.HasPrefix(releaseName, envName)
		} else {
			return false
		}
	}), true).Return(
		&release.Release{
			Name: "",
			Info: &release.Info{
				FirstDeployed: time2.Time{},
				LastDeployed:  time2.Time{},
				Deleted:       time2.Time{},
				Description:   "",
				Status:        release.StatusDeployed,
				Notes:         "",
				Resources: map[string][]runtime.Object{
					"deployment": {
						&unstructured.Unstructured{
							Object: map[string]any{
								"status": map[string]interface{}{
									"replicas":          1,
									"availableReplicas": 1,
								},
							},
						},
					},
				},
			},
			Chart:     nil,
			Config:    nil,
			Manifest:  "",
			Hooks:     nil,
			Version:   0,
			Namespace: "",
			Labels:    nil,
		},
		nil,
	)
}
