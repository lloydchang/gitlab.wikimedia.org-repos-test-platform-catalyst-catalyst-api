package main

import (
	"os/user"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/crypto"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

var (
	Repository       *persistence.Repository
	HelmClient       *kubernetes.HelmClient
	KubernetesClient *kubernetes.KubernetesClient
	HashFunction     crypto.Hash
	KnownCharts      kubernetes.KnownCharts
	EnvService       *service.EnvironmentService
)

func main() {
	setUpPersistence()
	loadKnownCharts()
	setUpCrypto()
	usr, _ := user.Current()
	kubeConfig := utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
	HelmClient = kubernetes.NewHelmClient(KnownCharts, kubeConfig)
	KubernetesClient = kubernetes.NewKubernetesClient(kubeConfig)
	EnvService = service.NewEnvironmentService(Repository, HelmClient, KnownCharts)
	RunRouter("0.0.0.0:" + utils.GetEnv("PORT", "8080"))
}

func setUpPersistence() {
	dbCon, err := persistence.GetMysqlDBConnection()
	utils.HandleError(err)
	Repository, err = persistence.NewRepository(dbCon)
	utils.HandleError(err)
}

func loadKnownCharts() {
	KnownCharts = kubernetes.KnownCharts{}
	err := KnownCharts.Load()
	utils.HandleError(err)
}

func setUpCrypto() {
	VerifyAdminToken()
	saltF := crypto.RandSalt{}
	HashFunction = crypto.DefaultArgon2idHash(saltF)
}
