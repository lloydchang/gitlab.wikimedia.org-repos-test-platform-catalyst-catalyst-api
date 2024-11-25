package bdd

import (
	"fmt"
	"net/http"
	"time"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd/mocks"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type Env struct {
	Id          int
	Name        string
	ReleaseName string
	Object      map[string]any
}

func CreateDefaultEnvironment(client Client) (env *Env) {
	res, env := CreateEnvironment(client, true, nil)
	Expect(res).To(HaveHTTPStatus(http.StatusAccepted))
	return
}

func CreateEnvironment(client Client, waitForRunning bool, delay *int) (res *http.Response, env *Env) {
	rc := Clients[client]
	envName := "BDD-Env-" + UniqueId()

	if client != NoAuth {
		mocks.MockEnvCreation(envName, delay)
	}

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

	env = &Env{Name: envName}
	ExtractBody(res, &env.Object)

	if client != NoAuth {
		env.Id = int(env.Object["id"].(float64))
		env.ReleaseName = env.Object["releaseName"].(string)
		if waitForRunning {
			// Make sure to consume mock expectations
			WaitForEnvRunning(rc, env)
		}
	}

	return
}

func WaitForEnvRunning(rc *RestClient, env *Env) {
	GinkgoHelper()

	Eventually(func() string {
		res, err := rc.Get(fmt.Sprintf("/environments/%d", env.Id))
		Expect(err).ShouldNot(HaveOccurred())

		ExtractBody(res, &env.Object)
		return env.Object["status"].(string)
	}).
		WithTimeout(10 * time.Second).
		WithPolling(2 * time.Second).
		Should(Equal("running"))
}

func UniqueId() string {
	return fmt.Sprintf("%d", GinkgoRandomSeed()+time.Now().UnixNano())
}
