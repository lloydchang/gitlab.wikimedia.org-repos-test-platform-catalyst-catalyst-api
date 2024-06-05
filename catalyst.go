package main

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gorm.io/gorm"
)

type ClientError interface {
	isClientError()
}

type DuplicateEnv struct {
	error
}

type DeletedEnv struct {
	error
}

type NotFound struct {
	error
}

type ValuesLintFailed struct {
	error
}

func (de DuplicateEnv) isClientError() {}

func (de DeletedEnv) isClientError() {}

func (de NotFound) isClientError() {}

func (de ValuesLintFailed) isClientError() {}

func GetEnvironments() (*[]model.Environment, error) {
	allEnvs, err := Repository.GetEnvs()
	if err != nil {
		return nil, err
	}
	return allEnvs, nil
}

func GetEnvironment(id uint) (*model.Environment, error) {
	env, err := Repository.GetEnv(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NotFound{fmt.Errorf("environment %d does not exist", id)}
		}
		return nil, err
	}
	if env.IsDeleted() {
		return nil, DeletedEnv{fmt.Errorf("environment %s has been deleted", env.Name)}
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
			return DuplicateEnv{fmt.Errorf("environment %s already exists", env.Name)}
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
			return nil, NotFound{fmt.Errorf("token %d does not exist", id)}
		}
		return nil, err
	}
	return token, nil
}
