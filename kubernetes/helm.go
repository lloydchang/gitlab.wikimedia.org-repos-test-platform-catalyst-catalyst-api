package kubernetes

import (
	"log"
	"os"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/release"
)

type HelmClient interface {
	GetRelease(relName string, getResourceInfo bool) (*release.Release, error)
	DeployChart(env *model.Environment) error
	DeleteRelease(relName string, getResourceInfo bool) (*release.UninstallReleaseResponse, error)
}

type DefaultHelmClient struct {
	settings     *cli.EnvSettings
	actionConfig *action.Configuration
	knownCharts  KnownCharts
}

func NewHelmClient(knownCharts KnownCharts, kubeconfig string) HelmClient {
	helmClient := new(DefaultHelmClient)

	helmClient.settings = cli.New()
	helmClient.settings.KubeConfig = kubeconfig
	//TODO: `default` is temporary
	helmClient.settings.SetNamespace("default")

	helmClient.actionConfig = new(action.Configuration)
	err := helmClient.actionConfig.Init(
		helmClient.settings.RESTClientGetter(),
		helmClient.settings.Namespace(),
		os.Getenv("HELM_DRIVER"),
		// The helm client can become quite verbose, disable logging for now
		func(format string, v ...interface{}) {},
	)
	utils.HandleError(err)

	helmClient.knownCharts = knownCharts

	return helmClient
}

func (hc *DefaultHelmClient) GetRelease(relName string, getResourceInfo bool) (*release.Release, error) {
	statusClient := action.NewStatus(hc.actionConfig)
	statusClient.ShowResources = getResourceInfo
	rel, err := statusClient.Run(relName)
	if err != nil {
		return nil, err
	}
	return rel, nil
}

func (hc *DefaultHelmClient) DeployChart(env *model.Environment) error {
	chart := hc.knownCharts.ByName[env.ChartName]
	chartPath, err := chart.Download()
	if err != nil {
		return err
	}

	chrt, err := loader.Load(chartPath)
	if err != nil {
		return err
	}

	// Apply overrides from environment to the chart values
	if len(env.ValuesAsObject.ObjImpl) > 0 {
		chartValues := model.Object{
			ObjImpl: chrt.Values,
			Err:     nil,
		}
		chartValues.DeepMerge(env.ValuesAsObject)
	}

	if hc.releaseExists(env.ReleaseName) {
		//TODO: If the release is in an inconsistent state ("pending-install", etc), we need to recover
		client := action.NewUpgrade(hc.actionConfig)
		client.Namespace = hc.settings.Namespace()
		rel, err := client.Run(env.ReleaseName, chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Updated release "%s" for chart "%s"`, rel.Name, env.ChartName)
	} else {
		client := action.NewInstall(hc.actionConfig)
		client.ReleaseName = env.ReleaseName
		client.Namespace = hc.settings.Namespace()
		rel, err := client.Run(chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Created release "%s" for chart "%s"`, rel.Name, env.ChartName)
	}

	return nil
}

func (hc *DefaultHelmClient) DeleteRelease(relName string, getResourceInfo bool) (*release.UninstallReleaseResponse, error) {
	_, err := hc.GetRelease(relName, true)
	if err != nil {
		return nil, err
	}
	uninstallClient := action.NewUninstall(hc.actionConfig)
	uninstallClient.KeepHistory = true
	uninstallRel, err := uninstallClient.Run(relName)
	if err != nil {
		return nil, err
	}
	return uninstallRel, nil
}

func (hc *DefaultHelmClient) releaseExists(relName string) bool {
	_, err := hc.GetRelease(relName, false)
	//TODO: Brittle, we should check the error
	return err == nil
}
