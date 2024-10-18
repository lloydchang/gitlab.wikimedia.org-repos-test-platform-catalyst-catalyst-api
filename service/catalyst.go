package service

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/crypto"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/persistence"
	"gorm.io/gorm"
)

type Catalyst struct {
	repo  *persistence.Repository
	helm  *kubernetes.HelmClient
	k8s   *kubernetes.KubernetesClient
	hash  crypto.Hash
	chrts kubernetes.KnownCharts
	svc   *EnvironmentService
}

func NewCatalyst(
	repo *persistence.Repository,
	helm *kubernetes.HelmClient,
	k8s *kubernetes.KubernetesClient,
	hash crypto.Hash,
	chrts kubernetes.KnownCharts,
	svc *EnvironmentService,
) *Catalyst {
	return &Catalyst{
		repo:  repo,
		helm:  helm,
		k8s:   k8s,
		hash:  hash,
		chrts: chrts,
		svc:   svc,
	}
}

func (c *Catalyst) GetAllEnvironments() (*[]model.Environment, error) {
	allEnvs, err := c.repo.GetEnvs()
	if err != nil {
		return nil, err
	}
	return allEnvs, nil
}

func (c *Catalyst) GetEnvironmentsByOwner(ownerId uint) (*[]model.Environment, error) {
	allEnvs, err := c.repo.GetEnvsByOwner(ownerId)
	if err != nil {
		return nil, err
	}
	return allEnvs, nil
}

func (c *Catalyst) GetEnvironment(id uint) (*model.Environment, error) {
	env, err := c.repo.GetEnv(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ue := catalystError.UnknownEntry{Err: fmt.Errorf("environment %d does not exist", id)}
			return nil, ue
		}
		return nil, err
	}
	if env.IsDeleted() {
		de := catalystError.DeletedEntry{Err: fmt.Errorf("environment %s has been deleted", env.Name)}
		return nil, de
	}
	return env, nil
}

func (c *Catalyst) GetCharts() []kubernetes.Chart {
	return c.chrts.Charts
}

func (c *Catalyst) GetChart(chartName string) (*kubernetes.ChartDetails, error) {
	chart := c.chrts.ByName[chartName]
	return chart.GetDetails()
}

// CreateEnvironmentAsync Function will deploy the environment to the target cluster, but will not wait to confirm that
// creation was successful
func (c *Catalyst) CreateEnvironmentAsync(env *model.Environment) error {
	env.Status = model.EnvStarting
	err := c.repo.SaveModel(env)
	if err != nil {
		if persistence.IsDuplicateEntry(err) {
			de := catalystError.DuplicateEntry{Err: fmt.Errorf("environment %s already exists", env.Name)}
			return de
		} else {
			return err
		}
	}

	// At this point we have inserted the new env in the DB and `env.ID` has been populated. Which
	// means `env.ReleaseName` can now be set
	env.ReleaseName = fmt.Sprintf("%s-%d", env.Name, env.Id)
	err = c.repo.SaveModel(env)
	if err != nil {
		return err
	}

	err = c.helm.DeployChart(env)
	if err != nil {
		return c.svc.MarkAsFailed(env, err)
	}

	go c.svc.UpdateDeploymentStatusFor(env)

	return nil
}

func (c *Catalyst) DeleteEnvironment(id uint) error {
	env, err := c.GetEnvironment(id)
	if err != nil {
		return err
	}

	err = c.repo.SoftDeleteEnv(env)
	if err != nil {
		return err
	}

	_, err = c.helm.DeleteRelease(env.ReleaseName)
	if err != nil {
		delErr := fmt.Errorf("failed to delete release %s for environment %s", env.ReleaseName, env.Name)
		return errors.Join(delErr, err)
	}
	return nil
}

func (c *Catalyst) GetEnvironmentLogs(id uint) ([]kubernetes.PodLogs, error) {
	env, err := c.GetEnvironment(id)
	if err != nil {
		return nil, err
	}

	deployments, err := c.helm.GetDeployments(env.ReleaseName)
	if err != nil {
		return nil, err
	}

	var logs []kubernetes.PodLogs
	for _, deployment := range deployments {
		matchLabels := deployment.Get("spec").Get("selector").Get("matchLabels").ObjImpl
		var podsLabelSelector string
		for lk, lv := range matchLabels {
			podsLabelSelector = lk + "=" + lv.(string)
			break
		}

		pods, err := c.k8s.GetPods(podsLabelSelector)
		if err != nil {
			return nil, err
		}

		for _, pod := range pods.Items {
			pLogs, err := c.k8s.GetLogs(&pod)
			if err != nil {
				return nil, err
			}
			logs = append(logs, pLogs...)
		}
	}

	return logs, nil
}

func (c *Catalyst) StreamContainerLogs(
	id uint,
	container [2]string,
	notifyError func(error),
	notifyEvent func(kubernetes.PodContainerLogs),
) {
	fmt.Println("in Catalyst#StreamContainerLogs")
	logsTerminated := 0
	errChan := make(chan error)
	logChan := make(chan kubernetes.PodContainerLogs)
	termChan := make(chan int)

	env, err := c.GetEnvironment(id)
	if err != nil {
		notifyError(err)
		return
	}

	// wait for pod to be ready
waitLoop:
	for {
		pod, err := c.k8s.GetPod(env.ReleaseName, container[0])
		// find pod with matching container name
		if err != nil {
			fmt.Println("Error getting pod: ", err)
			notifyError(err)
			return
		}
		for _, containerStatuses := range append(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses...) {
			fmt.Println("ContainerStatuses: ", containerStatuses)
			if containerStatuses.Name == container[1] {
				if containerStatuses.Ready {
					break waitLoop
				}
			}
		}
	}

	for _, container := range containers {
		fmt.Println("Container: ", container)
		pod, err := c.k8s.GetPod(env.ReleaseName, container[0])
		if err != nil {
			fmt.Println("Error getting pod: ", err)
			notifyError(err)
			return
		}

		go func() {
			err = c.k8s.StreamContainerLogs(pod, container[1], logChan)
			if err != nil {
				fmt.Println("Error streaming container logs: ", err)
				errChan <- err
			}
			logsTerminated++
			termChan <- logsTerminated
		}()

	for {
		select {
		case err := <-errChan:
			fmt.Println("Error channel msg: ", err)
			notifyError(err)
			return
		case msg, ok := <-logChan:
			notifyEvent(msg)
			if !ok {
				return
			}
		case terminated := <-termChan:
			fmt.Println("Logs terminated: ", terminated)	
			return
		}
	}
}

func (c *Catalyst) GetTokens() (*[]model.Token, error) {
	var tokens []model.Token
	err := c.repo.Find(&tokens).Error
	if err != nil {
		return nil, err
	}
	return &tokens, nil
}

func (c *Catalyst) CreateToken(token *model.Token) (string, error) {
	baseTokenValue, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}

	// Persist first so the id is populated
	err = c.repo.SaveModel(token)
	if err != nil {
		return "", err
	}

	tokenValue := fmt.Sprintf("%d-%s", token.Id, baseTokenValue)
	encodedHash, err := c.hash.EncodedHash(tokenValue)
	if err != nil {
		return "", c.repo.DeleteDueToError(token, err)
	}
	token.EncodedHash = encodedHash

	err = c.repo.SaveModel(token)
	if err != nil {
		return "", c.repo.DeleteDueToError(token, err)
	}

	return tokenValue, nil
}

func (c *Catalyst) GetToken(id uint) (*model.Token, error) {
	token := &model.Token{}
	err := c.repo.Get(token, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ue := catalystError.UnknownEntry{Err: fmt.Errorf("token %d does not exist", id)}
			return nil, ue
		}
		return nil, err
	}
	return token, nil
}
