package kubernetes

import (
	"fmt"
	"log"
	"os"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/release"
	"k8s.io/apimachinery/pkg/runtime"
)

type HelmClient interface {
	GetRelease(relName string, getResourceInfo bool) (*release.Release, error)
	GetDeployments(relName string) ([]*model.Object, error)
	DeployChart(env *model.Environment) error
	DeleteRelease(relName string, getResourceInfo bool) (*release.UninstallReleaseResponse, error)
}

type DefaultHelmClient struct {
	settings     *cli.EnvSettings
	actionConfig *action.Configuration
	knownCharts  KnownCharts
}

func NewHelmClient(knownCharts KnownCharts, kubeconfig string) HelmClient {
	helmClient := &DefaultHelmClient{}

	helmClient.settings = cli.New()
	helmClient.settings.KubeConfig = kubeconfig
	helmClient.settings.SetNamespace(namespace)

	helmClient.actionConfig = &action.Configuration{}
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

func (hc *DefaultHelmClient) GetDeployments(relName string) ([]*model.Object, error) {
	var depObjects []*model.Object
	deps, err := hc.getResources(relName, "deployment")
	if err != nil {
		return nil, err
	}

	for _, dep := range deps {
		depObjects = append(depObjects, &model.Object{
			ObjImpl: dep.(runtime.Unstructured).UnstructuredContent(),
		})
	}
	return depObjects, nil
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

func (hc *DefaultHelmClient) getResources(relName string, resourceType string) ([]runtime.Object, error) {
	rel, err := hc.GetRelease(relName, true)
	if err != nil {
		return nil, err
	}

	for resType, resources := range rel.Info.Resources {
		if !strings.Contains(strings.ToLower(resType), resourceType) {
			continue
		}
		return resources, nil
	}

	return nil, fmt.Errorf(`no resources of type "%s" found`, resourceType)
}

func (hc *DefaultHelmClient) releaseExists(relName string) bool {
	_, err := hc.GetRelease(relName, false)
	//TODO: Brittle, we should check the error
	return err == nil
}
