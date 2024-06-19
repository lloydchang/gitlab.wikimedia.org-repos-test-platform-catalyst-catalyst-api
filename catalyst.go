package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"gorm.io/gorm"
)

func GetEnvironmentsByOwner(currToken string) (*[]model.Environment, error) {
	currentTokenIDStr := strings.SplitN(currToken, "-", 2)[0]
	currentIDUint, _ := utils.ParseUint(currentTokenIDStr)
	if currToken != adminToken {
		allEnvs, err := Repository.GetEnvsByOwner(currentIDUint)
		if err != nil {
			return nil, err
		}
		return allEnvs, nil
	} else {
		allEnvs, err := Repository.GetEnvs()
		if err != nil {
			return nil, err
		}
		return allEnvs, nil
	}
}

func GetEnvironment(id uint) (*model.Environment, error) {
	env, err := Repository.GetEnv(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ue := catalystError.UnknownEntry{Err: fmt.Errorf("environment %d does not exist", id)}
			return nil, ue
		}
		return nil, err
	}
	if env.IsDeleted() {
		de := catalystError.DeletedEntry{Err: fmt.Errorf("environment %s has been deleted", env.Name)}
		return nil, de
	}
	return env, nil
}

func GetCharts() []kubernetes.Chart {
	return KnownCharts.Charts
}

func GetChart(chartName string) (*kubernetes.ChartDetails, error) {
	chart := KnownCharts.ByName[chartName]
	return chart.GetDetails()
}

// CreateEnvironmentAsync Function will deploy the environment to the target cluster, but will not wait to confirm that
// creation was successful
func CreateEnvironmentAsync(env *model.Environment) error {
	env.Status = model.EnvStarting
	err := Repository.SaveModel(env)
	if err != nil {
		if persistence.IsDuplicateEntry(err) {
			de := catalystError.DuplicateEntry{Err: fmt.Errorf("environment %s already exists", env.Name)}
			return de
		} else {
			return err
		}
	}

	// At this point we have inserted the new env in the DB and `env.ID` has been populated. Which
	// means `env.ReleaseName` can now be set
	env.ReleaseName = fmt.Sprintf("%s-%d", env.Name, env.ID)
	err = Repository.SaveModel(env)
	if err != nil {
		return err
	}

	err = HelmClient.DeployChart(env)
	if err != nil {
		return EnvService.MarkAsFailed(env, err)
	}

	go EnvService.UpdateDeploymentStatusFor(env)

	return nil
}

func DeleteEnvironment(id uint) error {
	env, err := GetEnvironment(id)
	if err != nil {
		return err
	}

	err = Repository.SoftDeleteEnv(env)
	if err != nil {
		return err
	}

	_, err = HelmClient.DeleteRelease(env.ReleaseName, true)
	if err != nil {
		delErr := fmt.Errorf("failed to delete release %s for environment %s", env.ReleaseName, env.Name)
		return errors.Join(delErr, err)
	}
	return nil
}

func GetEnvironmentLogs(id uint) ([]kubernetes.PodLogs, error) {
	env, err := GetEnvironment(id)
	if err != nil {
		return nil, err
	}
	var logs []kubernetes.PodLogs
	logs, err = KubernetesClient.GetContainerLogs(env, logs)
	if err != nil {
		return nil, err
	}
	return logs, nil
}

func GetTokens() (*[]model.Token, error) {
	var tokens []model.Token
	err := Repository.Find(&tokens).Error
	if err != nil {
		return nil, err
	}
	return &tokens, nil
}

func CreateToken(token *model.Token) (string, error) {
	baseTokenValue, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}

	// Persist first so the id is populated
	err = Repository.SaveModel(token)
	if err != nil {
		return "", err
	}

	tokenValue := fmt.Sprintf("%d-%s", token.Id, baseTokenValue)
	encodedHash, err := HashFunction.EncodedHash(tokenValue)
	if err != nil {
		return "", Repository.DeleteDueToError(token, err)
	}
	token.EncodedHash = encodedHash

	err = Repository.SaveModel(token)
	if err != nil {
		return "", Repository.DeleteDueToError(token, err)
	}

	return tokenValue, nil
}

func GetToken(id uint) (*model.Token, error) {
	token := &model.Token{}
	err := Repository.Get(token, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ue := catalystError.UnknownEntry{Err: fmt.Errorf("token %d does not exist", id)}
			return nil, ue
		}
		return nil, err
	}
	return token, nil
}
