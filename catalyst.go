package main

import (
	"errors"
	"fmt"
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

type EnvNotFound struct {
	error
}

func (de DuplicateEnv) isClientError() {}

func (de DeletedEnv) isClientError() {}

func (de EnvNotFound) isClientError() {}

func GetEnvironments() (*[]model.Environment, error) {
	allEnvs, err := Repository.GetEnvs()
	if err != nil {
		return nil, err
	}
	return allEnvs, nil
}

func GetEnvironment(id int64) (*model.Environment, error) {
	env, err := Repository.GetEnv(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, EnvNotFound{fmt.Errorf("environment %d does not exist", id)}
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
	err := Repository.SaveEnv(env)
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
	err = Repository.SaveEnv(env)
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

func DeleteEnvironment(id int64) error {
	env, err := GetEnvironment(id)
	if err != nil {
		return err
	}

	err = Repository.DeleteEnv(env)
	if err != nil {
		return err
	}

	_, err = HelmClient.DeleteRelease(env.ReleaseName, true)
	if err != nil {
		delErr := fmt.Errorf("Failed to delete release %s for environment %s", env.ReleaseName, env.Name)
		return errors.Join(delErr, err)
	}
	return nil
}
