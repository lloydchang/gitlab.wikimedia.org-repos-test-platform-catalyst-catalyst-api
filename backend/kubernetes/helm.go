package kubernetes

import (
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "helm.sh/helm/v3/pkg/action"
    "helm.sh/helm/v3/pkg/chart/loader"
    "helm.sh/helm/v3/pkg/cli"
    "helm.sh/helm/v3/pkg/release"
    "log"
    "os"
    "os/user"
)

type HelmClient struct {
    settings     *cli.EnvSettings
    actionConfig *action.Configuration
}

func NewHelmClient() *HelmClient {
    helmClient := new(HelmClient)

    helmClient.settings = cli.New()
    usr, _ := user.Current()
    helmClient.settings.KubeConfig = utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
    //TODO: `default` is temporary
    helmClient.settings.SetNamespace("default")

    helmClient.actionConfig = new(action.Configuration)
    err := helmClient.actionConfig.Init(
        helmClient.settings.RESTClientGetter(),
        helmClient.settings.Namespace(),
        os.Getenv("HELM_DRIVER"),
        log.Printf,
    )
    utils.HandleError(err)

    return helmClient
}

func (hc *HelmClient) DeployChart(chartName string, env *model.Environment) error {
    chartPath, err := utils.GetChartPath(chartName)
    if err != nil {
        return err
    }
    chrt, err := loader.Load(chartPath)
    if err != nil {
        return err
    }

    envValues := model.JSON(env.Values).AsObject()
    if envValues.Err != nil {
        return envValues.Err
    }
    // TODO: If the list of chart values from the env is not exhaustive, Helm will emit an error
    // We should control that as a client error
    chrt.Values = envValues.ObjImpl

    if hc.releaseExists(env.Name) {
        client := action.NewUpgrade(hc.actionConfig)
        client.Namespace = hc.settings.Namespace()
        rel, err := client.Run(env.Name, chrt, chrt.Values)
        if err != nil {
            return err
        }
        log.Printf(`Updated release "%s" for chart "%s"`, rel.Name, chartName)
    } else {
        client := action.NewInstall(hc.actionConfig)
        client.ReleaseName = env.Name
        client.Namespace = hc.settings.Namespace()
        rel, err := client.Run(chrt, chrt.Values)
        if err != nil {
            return err
        }
        log.Printf(`Created release "%s" for chart "%s"`, rel.Name, chartName)
    }

    return nil
}

func (hc *HelmClient) releaseExists(relName string) bool {
    _, err := hc.getRelease(relName)
    //TODO: Brittle, we should check the error
    return err == nil
}

func (hc *HelmClient) getRelease(relName string) (*release.Release, error) {
    getClient := action.NewGet(hc.actionConfig)
    rel, err := getClient.Run(relName)
    if err != nil {
        return nil, err
    }
    return rel, nil
}
