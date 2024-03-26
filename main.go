package main

import (
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

var Repository *persistence.Repository

func main() {
    setUpPersistence()
    RunRouter("0.0.0.0:" + utils.GetEnv("PORT", "8080"))
}

func setUpPersistence() {
    dbCon, err := persistence.GetMysqlDBConnection()
    utils.HandleError(err)
    Repository, err = persistence.NewRepository(dbCon)
    utils.HandleError(err)
}
