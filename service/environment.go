package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/release"
	"k8s.io/apimachinery/pkg/runtime"
)

// In minutes
var deploymentTimeout, _ = strconv.Atoi(utils.GetEnv("DEPLOYMENT_TIMEOUT", "10"))

type EnvironmentService struct {
	repo        *persistence.Repository
	hc          *kubernetes.HelmClient
	knownCharts kubernetes.KnownCharts
}

func NewEnvironmentService(repo *persistence.Repository, hc *kubernetes.HelmClient, knownCharts kubernetes.KnownCharts) *EnvironmentService {
	return &EnvironmentService{repo: repo, hc: hc, knownCharts: knownCharts}
}

func (es *EnvironmentService) MarkAsFailed(env *model.Environment, originalError error) error {
	env.Status = model.EnvFailed
	errUpd := es.repo.SaveModel(env)
	if errUpd != nil {
		return errors.Join(errUpd, originalError)
	} else {
		return originalError
	}
}

// UpdateDeploymentStatusFor verifies that a K8s deployment succeeded. Performs active waiting so
// it should normally be called in its own goroutine
func (es *EnvironmentService) UpdateDeploymentStatusFor(env *model.Environment) {
	timeoutDuration := time.Duration(deploymentTimeout) * time.Minute
	timeout, cancel := context.WithTimeout(context.Background(), timeoutDuration)
	defer cancel()
	for {
		rel, err := es.hc.GetRelease(env.ReleaseName, true)
		if err != nil {
			err = es.MarkAsFailed(env, err)
			log.Printf("%v", err)
			return
		}

		select {
		case <-timeout.Done():
			err = es.MarkAsFailed(
				env,
				fmt.Errorf("environment '%s' is not available after %d minutes",
					env.Name,
					int(timeoutDuration.Minutes()),
				),
			)
			log.Printf("%v", err)
			return
		default:
			if rel.Info.Status != release.StatusDeployed {
				err = es.MarkAsFailed(
					env,
					fmt.Errorf("deployment for environment '%s' failed. Status is '%v'",
						env.Name,
						rel.Info.Status,
					),
				)
				log.Printf("%v", err)
				return
			}

			// Even if the Helm release is marked as "deployed", that doesn't mean the deployment
			// succeeded. We verify the K8s deployments too
			if allK8sDeploymentsAreAvailable(rel) {
				env.Status = model.EnvRunning
				err = es.repo.SaveModel(env)
				if err != nil {
					log.Printf("%v", err)
				}
				return
			}

			time.Sleep(15 * time.Second)
		}
	}
}

func (es *EnvironmentService) MergeUserAndChartValues(env *model.Environment) (model.Object, *chart.Chart, error) {
	chart := es.knownCharts.ByName[env.ChartName]
	chartPath, err := chart.Download()
	if err != nil {
		return model.Object{}, nil, err
	}

	chrt, err := loader.Load(chartPath)
	if err != nil {
		return model.Object{}, nil, err
	}

	chartValues := model.Object{
		ObjImpl: chrt.Values,
		Err:     nil,
	}

	if len(env.ValuesAsObject.ObjImpl) > 0 {
		chartValues.DeepMerge(env.ValuesAsObject)
	}
	return chartValues, chrt, nil
}

func allK8sDeploymentsAreAvailable(rel *release.Release) bool {
	for resType, resources := range rel.Info.Resources {
		if !strings.Contains(strings.ToLower(resType), "deployment") {
			continue
		}

		for _, resource := range resources {
			resDetails := resource.(runtime.Unstructured).UnstructuredContent()
			resStatus := resDetails["status"].(map[string]any)
			if resStatus["replicas"] != resStatus["availableReplicas"] {
				return false
			}
		}
		break
	}
	return true
}
