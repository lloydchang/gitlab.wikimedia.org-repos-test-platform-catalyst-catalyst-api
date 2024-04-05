package main

import (
    "errors"
    "fmt"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "strconv"
    "strings"
)

type ClientError interface {
    isClientError()
}

type DuplicateEnv struct {
    error
}

func (de DuplicateEnv) isClientError() {}

type InvalidDomain struct {
    error
}

func (id InvalidDomain) isClientError() {}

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
    err = Repository.SaveEnv(env)

    if err != nil {
        //NOTE: Maybe we should allow repeated names?
        if persistence.IsDuplicateEntry(err) {
            return DuplicateEnv{fmt.Errorf("environment %s already exists", env.Name)}
        } else {
            return err
        }
    }

    //TODO: Need to handle other charts in the future
    err = HelmClient.DeployChart("mediawiki", env)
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

func validate(env *model.Environment) error {
    //TODO: Temporary flag so the current version of the code can be used with the only existing
    // mediawiki chart. Should be removed once the chart is updated
    if skip, _ := strconv.ParseBool(utils.GetEnv("SKIP_VALIDATION", "true")); skip {
        return nil
    }

    //TODO: The chart we are using at the moment (mediawiki) does not contain this value yet. Needs
    // to be updated/replaced
    coreIngress, err := model.JSON(env.Values).AsObject().Get("mediawikiCore").GetVal("ingress")
    if err != nil {
        return err
    }
    //NOTE: Instead of this, we could add the domain to the ingress hostname ourselves
    if !strings.HasSuffix(coreIngress, Domain) {
        return InvalidDomain{
            fmt.Errorf("ingress %s does not belong to domain %s", coreIngress, Domain),
        }
    }

    return nil
}
