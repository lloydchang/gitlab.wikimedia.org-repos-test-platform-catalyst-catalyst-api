package bdd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd/mocks"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/setup"
)

var baseApiUrl string

func StartUpApi(
	runnerId int,
	helmClientMock *mocks.MockHelmClient,
	k8sClientMock *mocks.MockKubernetesClient,
	suiteSetUp func(),
) {
	GinkgoHelper()

	os.Setenv("ADMIN_TOKEN", "0-550e8400-e29b-41d4-a716-446655440000")
	os.Setenv("CHARTS_CONFIG_LOCATION", "../../charts.yaml")
	os.Setenv("DB_USER", "root")
	os.Setenv("DB_PASS", "secret")
	os.Setenv("SKIP_AUTH", "false")

	suiteSetUp()

	s := &setup.Singletons{}
	var helmClientProvider setup.BackendDepProvider = func(s *setup.Singletons) any {
		return helmClientMock
	}
	var kubernetesClientProvider setup.BackendDepProvider = func(_ *setup.Singletons) any {
		return k8sClientMock
	}
	setup.WireUpCatalyst(
		s,
		setup.BackendDependencies{
			Helm: helmClientProvider,
			K8s:  kubernetesClientProvider,
		},
	)

	apiPort := 8080 + runnerId
	baseApiUrl = fmt.Sprintf("http://localhost:%d/api", apiPort)
	go s.Router.RunRouter(fmt.Sprintf("0.0.0.0:%d", apiPort))
	Eventually(func() int {
		if res, err := http.Get(fmt.Sprintf("http://localhost:%d/healthz", apiPort)); err == nil {
			return res.StatusCode
		} else {
			return -1
		}
	}).WithTimeout(2 * time.Second).WithPolling(500 * time.Millisecond).Should(Equal(http.StatusOK))
}

func ApiGet(apiPath string) (*http.Response, error) {
	return http.Get(baseApiUrl + apiPath)
}

func ApiPost(apiPath string, body any) (*http.Response, error) {
	jsonBody, _ := json.Marshal(body)
	return http.Post(baseApiUrl+apiPath, "application/json", bytes.NewBuffer(jsonBody))
}

func ExtractBody(res *http.Response, buf any) {
	GinkgoHelper()

	resBody, err := io.ReadAll(res.Body)
	defer res.Body.Close()
	Expect(err).ShouldNot(HaveOccurred())

	err = json.Unmarshal(resBody, buf)
	Expect(err).ShouldNot(HaveOccurred())
}
