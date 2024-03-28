package main

import (
    "errors"
    "fmt"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
    "strings"
)

type ClientError error

type DuplicateEnv struct {
    ClientError
}

type InvalidDomain struct {
    ClientError
}

// CreateEnvironmentAsync Function will deploy the environment to the target cluster, but will not wait to confirm that
// creation was successful
func CreateEnvironmentAsync(env *model.Environment) error {
    err := validate(env)
    if err != nil {
        return err
    }

    //TODO: Should we just set this to running here? Or run some post-call async check that sets the running state?
    // Or check the status every time an env is retrieved?
    env.Status = model.EnvStarting
    err = Repository.Save(env)

    if err != nil {
        //NOTE: Maybe we should allow repeated names?
        if persistence.IsDuplicateEntry(err) {
            return DuplicateEnv{fmt.Errorf("environment %s already exists", env.Name)}
        } else {
            return err
        }
    }

    //TODO: Need to handle other charts in the future
    overrides := map[string]string{
        "ingress.hostName": env.Values.MediawikiCore.Ingress,
    }
    err = HelmClient.DeployChart("mediawiki", env, overrides)
    if err != nil {
        env.Status = model.EnvFailed
        errUpd := Repository.Save(env)
        if errUpd != nil {
            return errors.Join(errUpd, err)
        } else {
            return err
        }
    }
    return nil
}

func validate(env *model.Environment) error {
    coreIngress := env.Values.MediawikiCore.Ingress
    //NOTE: Instead of this, we could add the domain to the ingress hostname ourselves
    if !strings.HasSuffix(coreIngress, Domain) {
        return InvalidDomain{
            fmt.Errorf("ingress %s does not belong to domain %s", coreIngress, Domain),
        }
    }

    return nil
}
