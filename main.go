package main

import (
	"errors"
	"os/user"
	"time"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/crypto"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

const (
	AdminTokenDescription = "Admin token placeholder"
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
	setUpAdminToken()
}

func setUpAdminToken() {
	token, err := GetToken(1)
	if _, ok := err.(catalystError.UnknownEntry); ok {
		encodedHash, err := HashFunction.EncodedHash(adminToken)
		utils.HandleError(err)
		newAdminToken := model.Token{
			Description: AdminTokenDescription,
			CreatedAt:   time.Now(),
			EncodedHash: encodedHash,
		}
		saveErr := Repository.SaveModel(&newAdminToken)
		utils.HandleError(saveErr)
		if newAdminToken.Id != 1 {
			utils.HandleError(errors.New("Token ID does not meet Admin Token requirements "))
		}
	} else {
		if token.Description != AdminTokenDescription {
			utils.HandleError(errors.New("Token Description does not match Admin Token description requirements "))
		}
	}
}
