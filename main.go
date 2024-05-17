package main

import (
	"os/user"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

var (
	Repository       *persistence.Repository
	HelmClient       *kubernetes.HelmClient
	KubernetesClient *kubernetes.KubernetesClient
	KnownCharts      kubernetes.KnownCharts
	EnvService       *service.EnvironmentService
	KubeConfig       string
)

func main() {
	setUpPersistence()
	loadKnownCharts()
	usr, _ := user.Current()
	KubeConfig = utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
	HelmClient = kubernetes.NewHelmClient(KnownCharts, KubeConfig)
	KubernetesClient = kubernetes.NewKubernetesClient(KubeConfig)
	EnvService = service.NewEnvironmentService(Repository, HelmClient)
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
