package main

import (
    "errors"
    "fmt"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/backend/kubernetes"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
)

type DuplicateEnv struct {
    error
}

// CreateEnvironmentAsync Function will deploy the environment to the target cluster, but will not wait to confirm that
// creation was successful
func CreateEnvironmentAsync(env *model.Environment) error {
    //TODO: Should we just set this to running here? Or run some post-call async check that sets the running state?
    // Or check the status every time an env is retrieved?
    env.Status = model.EnvStarting
    err := Repository.CreateEnv(env)

    if err != nil {
        if persistence.IsDuplicateEntry(err) {
            return DuplicateEnv{fmt.Errorf("environment %s already exists", env.Name)}
        } else {
            return err
        }
    }

    err = kubernetes.DeployChart("mediawiki", env)
    if err != nil {
        env.Status = model.EnvFailed
        errUpd := Repository.UpdateEnv(env)
        if errUpd != nil {
            return errors.Join(errUpd, err)
        } else {
            return err
        }
    }
    return nil
}
