package setup

import (
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/auth"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/crypto"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/router"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

type Singletons struct {
	Repository       *persistence.Repository
	KnownCharts      kubernetes.KnownCharts
	HashFunction     crypto.Hash
	HelmClient       kubernetes.HelmClient
	KubernetesClient kubernetes.KubernetesClient
	EnvService       *service.EnvironmentService
	Catalyst         *service.Catalyst
	Auth             *auth.Auth
	Access           *router.Access
	Router           *router.Router
}

type BackendDependencies struct {
	Helm BackendDepProvider
	K8s  BackendDepProvider
}

type BackendDepProvider func(s *Singletons) any

func WireUpCatalyst(s *Singletons, bd BackendDependencies) {
	setUpPersistence(s)
	loadKnownCharts(s)
	s.HelmClient = bd.Helm(s).(kubernetes.HelmClient)
	s.KubernetesClient = bd.K8s(s).(kubernetes.KubernetesClient)
	s.KubernetesClient.SetUpNamespace()
	s.EnvService = service.NewEnvironmentService(
		s.Repository,
		s.HelmClient,
		s.KnownCharts,
	)
	setUpCrypto(s)
	s.Catalyst = service.NewCatalyst(
		s.Repository,
		s.HelmClient,
		s.KubernetesClient,
		s.HashFunction,
		s.KnownCharts,
		s.EnvService,
	)
	setUpAuth(s)
	s.Access = router.NewAccess(s.Catalyst)
	s.Router = router.NewRouter(
		s.KnownCharts,
		s.HashFunction,
		s.Auth,
		s.Access,
		s.EnvService,
		s.Catalyst,
	)
}

func setUpPersistence(s *Singletons) {
	dbCon, err := persistence.GetMysqlDBConnection()
	utils.HandleError(err)
	s.Repository, err = persistence.NewRepository(dbCon)
	utils.HandleError(err)
}

func loadKnownCharts(s *Singletons) {
	s.KnownCharts = kubernetes.KnownCharts{}
	err := s.KnownCharts.Load()
	utils.HandleError(err)
}

func setUpCrypto(s *Singletons) {
	saltF := crypto.RandSalt{}
	s.HashFunction = crypto.DefaultArgon2idHash(saltF)
}

func setUpAuth(s *Singletons) {
	s.Auth = auth.NewAuth(s.HashFunction, s.Catalyst)
	auth.VerifyAdminToken()
}
