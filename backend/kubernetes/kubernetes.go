package kubernetes

import (
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "helm.sh/helm/v3/pkg/action"
    "helm.sh/helm/v3/pkg/chart/loader"
    "log"
    "os"
    "os/user"

    "helm.sh/helm/v3/pkg/cli"
)

func DeployChart(chartName string, env *model.Environment) error {
    //TODO: This is reusable state
    settings := cli.New()
    usr, _ := user.Current()
    settings.KubeConfig = utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
    settings.SetNamespace("default")

    actionConfig := new(action.Configuration)
    err := actionConfig.Init(
        settings.RESTClientGetter(), settings.Namespace(), os.Getenv("HELM_DRIVER"), log.Printf,
    )
    if err != nil {
        return err
    }

    chartPath, err := utils.GetChartPath(chartName)
    if err != nil {
        return err
    }
    chart, err := loader.Load(chartPath)
    if err != nil {
        return err
    }

    client := action.NewInstall(actionConfig)
    client.ReleaseName = env.Name
    client.Namespace = settings.Namespace()
    rel, err := client.Run(chart, chart.Values)
    if err != nil {
        return err
    }

    log.Printf(`Created release "%s" for chart "%s"`, rel.Name, chartName)
    return nil
}
