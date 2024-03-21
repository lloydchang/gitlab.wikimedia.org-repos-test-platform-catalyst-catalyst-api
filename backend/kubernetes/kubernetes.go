package kubernetes

import (
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "helm.sh/helm/v3/pkg/action"
    "helm.sh/helm/v3/pkg/chart/loader"
    "log"
    "os"
    "os/user"

    "helm.sh/helm/v3/pkg/cli"
)

func DeployChart(chartName string) {
    settings := cli.New()
    usr, _ := user.Current()
    settings.KubeConfig = utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
    settings.SetNamespace("default")

    actionConfig := new(action.Configuration)
    err := actionConfig.Init(
        settings.RESTClientGetter(), settings.Namespace(), os.Getenv("HELM_DRIVER"), log.Printf,
    )
    utils.HandleError(err)

    chartPath, err := utils.GetChartPath(chartName)
    utils.HandleError(err)
    chart, err := loader.Load(chartPath)
    utils.HandleError(err)

    client := action.NewInstall(actionConfig)
    client.ReleaseName = "release-" + chartName
    client.Namespace = settings.Namespace()
    rel, err := client.Run(chart, chart.Values)
    utils.HandleError(err)

    log.Printf(`Created release "%s" for chart "%s\n"`, rel.Name, chartName)
}
