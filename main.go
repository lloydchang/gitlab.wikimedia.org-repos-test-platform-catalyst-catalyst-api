package main

import (
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/backend/kubernetes"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

var (
    Repository *persistence.Repository
    HelmClient *kubernetes.HelmClient
    Domain     string
)

func main() {
    Domain = utils.GetEnv("DOMAIN", ".catalyst.wmcloud.org")
    setUpPersistence()
    HelmClient = kubernetes.NewHelmClient()
    RunRouter("0.0.0.0:" + utils.GetEnv("PORT", "8080"))
}

func setUpPersistence() {
    dbCon, err := persistence.GetMysqlDBConnection()
    utils.HandleError(err)
    Repository, err = persistence.NewRepository(dbCon)
    utils.HandleError(err)
}
