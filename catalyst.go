package main

import (
	"errors"
	"fmt"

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

func (de DuplicateEnv) isClientError() {}

func GetEnvironments() (*[]model.Environment, error) {
	allEnvs, err := Repository.GetEnvs()
	if err != nil {
		return nil, err
	}
	return allEnvs, nil
}

func GetCharts() ([]kubernetes.Chart, error) {
	allCharts := KnownCharts.Charts
	return allCharts, nil
}

// CreateEnvironmentAsync Function will deploy the environment to the target cluster, but will not wait to confirm that
// creation was successful
func CreateEnvironmentAsync(env *model.Environment) error {
	//TODO: Should we just set this to running here? Or run some post-call async check that sets the running state?
	// Or check the status every time an env is retrieved?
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
		env.Status = model.EnvFailed
		errUpd := Repository.SaveEnv(env)
		if errUpd != nil {
			return errors.Join(errUpd, err)
		} else {
			return err
		}
	}
	return nil
}
