package kubernetes

import (
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "helm.sh/helm/v3/pkg/action"
    "helm.sh/helm/v3/pkg/chart"
    "helm.sh/helm/v3/pkg/chart/loader"
    "helm.sh/helm/v3/pkg/cli"
    "helm.sh/helm/v3/pkg/release"
    "log"
    "os"
    "os/user"
    "strings"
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

func (hc *HelmClient) DeployChart(
    chartName string,
    env *model.Environment,
    overrides map[string]string,
) error {
    chartPath, err := utils.GetChartPath(chartName)
    if err != nil {
        return err
    }
    chrt, err := loader.Load(chartPath)
    if err != nil {
        return err
    }
    applyOverrides(chrt, overrides)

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

func applyOverrides(chart *chart.Chart, overrides map[string]string) {
    for key, val := range overrides {
        var node map[string]interface{}
        nesting := strings.Split(key, ".")

        if len(nesting) > 1 {
            node = chart.Values[nesting[0]].(map[string]interface{})
            for _, nodeName := range nesting[1 : len(nesting)-1] {
                node = node[nodeName].(map[string]interface{})
            }
            node[nesting[len(nesting)-1]] = val
        } else {
            chart.Values[nesting[0]] = val
        }
    }
}
