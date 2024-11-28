package auth

import (
	"fmt"
	"net/http"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/bdd/mocks"
	"go.uber.org/mock/gomock"
)

var mcc *gomock.Controller

func TestEnvss(t *testing.T) {
	RegisterFailHandler(Fail)
	mcc = gomock.NewController(t)
	RunSpecs(t, "Authentication & Access Suite")
}

var _ = BeforeSuite(func() {
	bdd.DefaultSuiteSetup(mcc)
})

var _ = Describe("Testing authentication & access control", Label("Auth"), func() {
	Context(`catalyst API is running`, func() {
		var res *http.Response
		var err error

		Describe("testing environment endpoints for different clients", func() {
			var env *bdd.Env
			defaultChecks :=
				func(
					client bdd.Client,
					endpointCallUsing func(client bdd.Client) (*http.Response, error),
					prepareCallForEnv func(),
					otherUserExpectedStatus int,
				) {
					By("owner should have access")
					if prepareCallForEnv != nil {
						prepareCallForEnv()
					}
					res, err = endpointCallUsing(client)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusOK))

					By("unauthenticated calls should not be allowed")
					res, err = endpointCallUsing(bdd.NoAuth)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusUnauthorized))

					By("other users should not have access")
					otherClient := bdd.User2
					if client == bdd.User2 {
						otherClient = bdd.User
					}
					res, err = endpointCallUsing(otherClient)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusForbidden))

					if client != bdd.Admin {
						By("admin should have access")
						if prepareCallForEnv != nil {
							prepareCallForEnv()
						}
						res, err = endpointCallUsing(bdd.Admin)
						Expect(err).ShouldNot(HaveOccurred())
						Expect(res).To(HaveHTTPStatus(http.StatusOK))
					}
				}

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
						http.StatusForbidden,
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
							mocks.MockPodLogs(env.Name, true)
						},
						http.StatusForbidden,
					)
				},
				Entry("when the client is an admin", bdd.Admin),
				Entry("when the client is a user", bdd.User),
			)

			DescribeTable("DELETE /environments/:id",
				func(client bdd.Client) {
					defaultChecks(
						client,
						func(client bdd.Client) (*http.Response, error) {
							return bdd.Clients[client].Delete(fmt.Sprintf("/environments/%d", env.Id))
						},
						func() {
							env = bdd.CreateDefaultEnvironment(client)
							mocks.MockEnvDeletion(env.Name)
						},
						// TODO: This should probably be a 403
						http.StatusGone,
					)

					By("owner should have access to deleted status")
					res, err = bdd.Clients[client].Get(fmt.Sprintf("/environments/%d", env.Id))
					Expect(err).ShouldNot(HaveOccurred())
					Expect(res).To(HaveHTTPStatus(http.StatusGone))
				},
				Entry("when the client is an admin", bdd.Admin),
				Entry("when the client is a user", bdd.User),
			)
		})
	})
})
