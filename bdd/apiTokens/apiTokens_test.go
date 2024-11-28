package auth

import (
	"fmt"
	"net/http"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd"
	"go.uber.org/mock/gomock"
)

var mc *gomock.Controller

func TestEnvs(t *testing.T) {
	RegisterFailHandler(Fail)
	mc = gomock.NewController(t)
	RunSpecs(t, "Authentication & Access Suite")
}

var _ = BeforeSuite(func() {
	bdd.DefaultSuiteSetup(mc)
})

var _ = Describe("Testing authentication & access control", Label("Auth"), func() {
	Context("catalyst API is running", func() {
		var res *http.Response
		var err error

		defaultChecks := func(
			client bdd.Client,
			endpointCallUsing func(client bdd.Client) (*http.Response, error),
			prepareCallForEnv func(),
		) {
			By("owner should have access")
			if prepareCallForEnv != nil {
				prepareCallForEnv()
			}
			res, err = endpointCallUsing(client)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(res).To(HaveHTTPStatus(http.StatusOK))

			By("unauthenticated users should not have access")
			res, err = endpointCallUsing(bdd.NoAuth)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

			By("regular users should not have access")
			res, err = endpointCallUsing(bdd.User)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(res).To(HaveHTTPStatus(http.StatusForbidden))
		}

		// Existing functionality for environments
		Describe("Access control tests for environments", func() {
			var env *bdd.Env

			DescribeTable("POST /environments",
				func(client bdd.Client, expectedStatus int) {
					res, _ = bdd.NewEnvBuilder().CreateUsing(client)
					Expect(res).To(HaveHTTPStatus(expectedStatus))
				},
				Entry("when the client is an admin", bdd.Admin, http.StatusAccepted),
				Entry("when the client is a user", bdd.User, http.StatusAccepted),
				Entry("when the client is not authenticated", bdd.NoAuth, http.StatusUnauthorized),
			)

			DescribeTable("GET /environments",
				func(client bdd.Client, expectedStatus int) {
					res, err = bdd.Clients[client].Get("/environments")
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(expectedStatus))
				},
				Entry("when the client is an admin", bdd.Admin, http.StatusOK),
				Entry("when the client is a user", bdd.User, http.StatusOK),
				Entry("when the client is not authenticated", bdd.NoAuth, http.StatusUnauthorized),
			)

			DescribeTable("GET /environments/:id",
				func(client bdd.Client) {
					env = bdd.CreateDefaultEnvironment(client)
					defaultChecks(
						client,
						func(client bdd.Client) (*http.Response, error) {
							return bdd.Clients[client].Get(fmt.Sprintf("/environments/%d", env.Id))
						},
						nil,
					)
				},
				Entry("when the client is an admin", bdd.Admin),
				Entry("when the client is a user", bdd.User),
			)

			DescribeTable("GET /environments/:id/logs",
				func(client bdd.Client) {
					env = bdd.CreateDefaultEnvironment(client)
					defaultChecks(
						client,
						func(client bdd.Client) (*http.Response, error) {
							return bdd.Clients[client].Get(fmt.Sprintf("/environments/%d/logs", env.Id))
						},
						func() {
							bdd.MockPodLogs(env.Name, true)
						},
					)
				},
				Entry("when the client is an admin", bdd.Admin),
				Entry("when the client is a user", bdd.User),
			)

			DescribeTable("DELETE /environments/:id",
				func(client bdd.Client) {
					env = bdd.CreateDefaultEnvironment(client)
					defaultChecks(
						func(client bdd.Client) (*http.Response, error) {
							return bdd.Clients[client].Get(fmt.Sprintf("/environments/%d", env.Id))
						},
						http.StatusOK,
						http.StatusForbidden,
					)
				},
				Entry("when the client is an admin", bdd.Admin),
				Entry("when the client is a user", bdd.User),
			)
		})

		// Testing auth for apiTokens
		Describe("Access control tests for /apiTokens", func() {
			DescribeTable("POST /apiTokens",
				func(client bdd.Client, expectedStatus int) {
					res, err = bdd.Clients[client].Post("/apiTokens", nil)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(expectedStatus))
				},
				Entry("when the client is an admin", bdd.Admin, http.StatusCreated),
				Entry("when the client is a user", bdd.User, http.StatusForbidden),
				Entry("when the client is not authenticated", bdd.NoAuth, http.StatusUnauthorized),
			)

			DescribeTable("GET /apiTokens",
				func(client bdd.Client, expectedStatus int) {
					res, err = bdd.Clients[client].Get("/apiTokens")
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(expectedStatus))
				},
				Entry("when the client is an admin", bdd.Admin, http.StatusOK),
				Entry("when the client is a user", bdd.User, http.StatusForbidden),
				Entry("when the client is not authenticated", bdd.NoAuth, http.StatusUnauthorized),
			)

			DescribeTable("GET /apiTokens/:id",
				func(client bdd.Client, expectedStatus int) {
					var tokenID int
					if client == bdd.Admin {
						res, err := bdd.Clients[client].Post("/apiTokens", nil)
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusCreated))
						tokenID = bdd.ExtractIDFromResponse(res) // Helper to extract token ID
					}
				},
			)
		})
	})
})
