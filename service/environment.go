package service

import (
	"log"
	"strconv"
	"time"

	"github.com/go-errors/errors"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/persistence"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/release"
)

// In minutes
var deploymentTimeout, _ = strconv.Atoi(utils.GetEnv("DEPLOYMENT_TIMEOUT", "10"))

type EnvironmentService struct {
	repo   *persistence.Repository
	hc     *kubernetes.HelmClient
	k8s    *kubernetes.KubernetesClient
	kchrts kubernetes.KnownCharts
}

func NewEnvironmentService(
	repo *persistence.Repository,
	hc *kubernetes.HelmClient,
	k8s *kubernetes.KubernetesClient,
	kchrts kubernetes.KnownCharts,
) *EnvironmentService {
	return &EnvironmentService{
		repo:   repo,
		hc:     hc,
		k8s:    k8s,
		kchrts: kchrts,
	}
}

func (es *EnvironmentService) MarkAsFailed(env *model.Environment, originalError error) error {
	return MarkAsFailed(es.repo, env, originalError)
}

// MarkAsFailed Useful inside of transactions
func MarkAsFailed(repo *persistence.Repository, env *model.Environment, originalError error) error {
	env.Status = model.EnvFailed
	errUpd := repo.SaveModel(env)
	if errUpd != nil {
		return errors.New(errors.Join(errUpd, originalError))
	} else {
		return originalError
	}
}

// CheckForFailedDeploymentResources checks no resources associated to the deployment failed to be
// created
func (es *EnvironmentService) CheckForFailedDeploymentResources(env *model.Environment) error {
	cannotCheckMessage := func(env *model.Environment, err error) {
		log.Printf(
			"WARNING: Could not check status of deployment resources for env '%s' due to:\n%v",
			env.Name,
			err,
		)
	}

	hdeps, err := es.hc.GetDeployments(env.ReleaseName)
	if err != nil {
		cannotCheckMessage(env, err)
	}

	for _, hdep := range hdeps {
		depName, err := utils.Get(hdep, "metadata", "name")
		if err != nil {
			cannotCheckMessage(env, err)
		}
		deployment, err := es.k8s.GetDeployment(depName.(string))
		if err != nil {
			cannotCheckMessage(env, err)
		}
		for _, condition := range deployment.Status.Conditions {
			if condition.Reason == "FailedCreate" {
				return errors.Errorf(
					"environment %s failed. Error condition is:\n%s",
					env.Name,
					condition.Message,
				)
			}
		}
	}
	return nil
}

// WaitForDeploymentToSucceed verifies that a K8s deployment finished with all requested replicas
// available. Performs active waiting so it should normally be called in its own goroutine
func (es *EnvironmentService) WaitForDeploymentToSucceed(env *model.Environment) {
	done := false
	for {
		// The env can be modified concurrently by other operations, hence the locking transaction
		tErr := es.repo.WithLockingTransaction(func(tRep *persistence.Repository) error {
			lockedEnv, err := tRep.GetEnv(env.Id)

			failMessage := func(err error) {
				log.Printf(
					"Environment '%s' failed to transition to 'running' due to:\n%v",
					lockedEnv.Name,
					err.(catalystError.CatalystError).ErrorStack(),
				)
			}
			failDueTo := func(err error) error {
				done = true
				failMessage(err)
				return MarkAsFailed(tRep, lockedEnv, nil)
			}

			if err != nil {
				return failDueTo(err)
			}

			// The env might have already been deleted at this stage
			if lockedEnv.Status == model.EnvDeleted {
				done = true
				return nil
			}

			rel, err := es.hc.GetRelease(lockedEnv.ReleaseName, true)
			if err != nil {
				return failDueTo(err)
			}
			if rel.Info.Status != release.StatusDeployed {
				err = errors.Errorf("deployment for environment '%s' failed. Status is '%v'",
					lockedEnv.Name,
					rel.Info.Status,
				)
				return failDueTo(err)
			}

			// Even if the Helm release is marked as "deployed", that doesn't mean the deployment
			// succeeded. We verify the K8s deployments too for:
			// * Resource creation errors
			// * Env is running (=all replicas are available) within the required deadline
			err = es.CheckForFailedDeploymentResources(lockedEnv)
			if err != nil {
				rErr := errors.Errorf("resource creation for environment '%s' failed due to:\n%v",
					lockedEnv.Name,
					err,
				)
				return failDueTo(rErr)
			}
			err = es.UpdateStatusUsing(tRep, lockedEnv)
			if err != nil {
				return failDueTo(err)
			}
			switch lockedEnv.Status {
			case model.EnvRunning:
				done = true
			case model.EnvFailed:
				done = true
				err = errors.Errorf("environment '%s' is not available after %d minute(s)",
					lockedEnv.Name,
					deploymentTimeout,
				)
				failMessage(err)
			}
			return nil
		})
		if tErr != nil {
			log.Println("Transaction canceled:\n", tErr.(catalystError.CatalystError).ErrorStack())
			done = true
		}

		if done {
			return
		}
		time.Sleep(10 * time.Second)
	}
}

func (es *EnvironmentService) UpdateStatus(env *model.Environment) error {
	return es.UpdateStatusUsing(es.repo, env)
}

// UpdateStatusUsing useful when called inside an existing transaction running in `repo`
func (es *EnvironmentService) UpdateStatusUsing(repo *persistence.Repository, env *model.Environment) error {
	return repo.WithLockingTransaction(func(tRep *persistence.Repository) error {
		lockedEnv, err := tRep.GetEnv(env.Id)
		if err != nil {
			return err
		}

		status := es.GetCurrentStatus(lockedEnv)
		if lockedEnv.Status != status {
			lockedEnv.Status = status
			err = tRep.SaveModel(lockedEnv)
			if err == nil {
				*env = *lockedEnv
			}
			return err
		}
		return nil
	})
}

func (es *EnvironmentService) GetCurrentStatus(env *model.Environment) string {
	if env.Status == model.EnvDeleted {
		return model.EnvDeleted
	}

	envIsRunning := es.allK8sDeploymentsAreAvailable(env.ReleaseName)
	if envIsRunning {
		return model.EnvRunning
	}

	envTimeout := env.CreatedAt.Add(time.Duration(deploymentTimeout) * time.Minute)
	if env.Status == model.EnvStarting && time.Now().Before(envTimeout) {
		return model.EnvStarting
	}
	return model.EnvFailed
}

func (es *EnvironmentService) allK8sDeploymentsAreAvailable(relName string) bool {
	deployments, err := es.hc.GetDeployments(relName)
	if len(deployments) == 0 || err != nil {
		return false
	}

	for _, deployment := range deployments {
		replicas, errR := utils.Get(deployment, "status", "replicas")
		availReplicas, errA := utils.Get(deployment, "status", "availableReplicas")
		if errR != nil || errA != nil {
			return false
		}

		if replicas != availReplicas {
			return false
		}
	}

	return true
}
