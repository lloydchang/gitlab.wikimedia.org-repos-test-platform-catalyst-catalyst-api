package main

import (
	"fmt"
	"log"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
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
		return nil, err
	}
	if env.ID == 0 {
		return nil, EnvNotFound{fmt.Errorf("environment %d does not exist", id)}
	}
	if env.IsDeleted() {
		return nil, DeletedEnv{fmt.Errorf("environment %s has been deleted", env.Name)}
	}
	return env, nil
}

func GetCharts() []kubernetes.Chart {
	return KnownCharts.Charts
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

	err = HelmClient.DeployChart(env)
	if err != nil {
		return EnvService.MarkAsFailed(env, err)
	}

	go EnvService.UpdateDeploymentStatusFor(env)

	return nil
}

func DeleteEnvironment(id int64) error {
	env, err := Repository.GetEnv(id)
	if err != nil {
		return err
	}
	env.Status = model.EnvDeleted
	err = Repository.DeleteEnv(env, id)
	if err != nil {
		return err
	}
	env.Status = model.EnvDeleted
	err = Repository.SaveEnv(env)
	if err != nil {
		return err
	}
	_, err = HelmClient.DeleteRelease(env.Name, true)
	if err != nil {
		log.Printf("Failed to delete %s: %v", env.Name, err)
	}
	return nil
}
