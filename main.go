package main

import (
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

var (
	Repository  *persistence.Repository
	HelmClient  *kubernetes.HelmClient
	KnownCharts kubernetes.KnownCharts
	EnvService  *service.EnvironmentService
)

func main() {
	setUpPersistence()
	loadKnownCharts()
	HelmClient = kubernetes.NewHelmClient(KnownCharts)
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
