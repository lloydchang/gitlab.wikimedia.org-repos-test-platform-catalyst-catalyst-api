package kubernetes

import (
	"fmt"
	"log"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"

	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/release"
	"k8s.io/apimachinery/pkg/runtime"
)

type HelmClient struct {
	helmWrapper HelmClientWrapper
	knownCharts KnownCharts
}

func NewHelmClient(
	helmWrapper HelmClientWrapper,
	knownCharts KnownCharts,
) *HelmClient {
	helmClient := &HelmClient{
		helmWrapper: helmWrapper,
		knownCharts: knownCharts,
	}
	return helmClient
}

func (hc *HelmClient) GetRelease(relName string, getResourceInfo bool) (*release.Release, error) {
	return hc.helmWrapper.GetRelease(relName, getResourceInfo)
}

func (hc *HelmClient) GetDeployments(relName string) ([]*model.Object, error) {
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

func (hc *HelmClient) DeployChart(env *model.Environment) error {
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
		rel, err := hc.helmWrapper.UpgradeRelease(env.ReleaseName, chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Updated release "%s" for chart "%s"`, rel.Name, env.ChartName)
	} else {
		rel, err := hc.helmWrapper.InstallRelease(env.ReleaseName, chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Created release "%s" for chart "%s"`, rel.Name, env.ChartName)
	}

	return nil
}

func (hc *HelmClient) DeleteRelease(relName string) (*release.UninstallReleaseResponse, error) {
	_, err := hc.GetRelease(relName, true)
	if err != nil {
		return nil, err
	}
	uninstallRel, err := hc.helmWrapper.UninstallRelease(relName)
	if err != nil {
		return nil, err
	}
	return uninstallRel, nil
}

func (hc *HelmClient) getResources(relName string, resourceType string) ([]runtime.Object, error) {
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

func (hc *HelmClient) releaseExists(relName string) bool {
	_, err := hc.GetRelease(relName, false)
	//TODO: Brittle, we should check the error
	return err == nil
}
