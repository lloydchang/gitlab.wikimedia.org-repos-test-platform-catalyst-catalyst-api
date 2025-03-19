package validation

import (
	"github.com/gin-gonic/gin/binding"
	"github.com/go-errors/errors"
	"github.com/go-playground/validator/v10"
	"github.com/santhosh-tekuri/jsonschema/v5"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/utils"
)

const KnownChart = "knownchart"

type customErrorFunc func(validator.FieldError) error

var CustomErrors = map[string]customErrorFunc{
	KnownChart: getUnknownChartError,
}

type CustomValidations struct {
	ctx Context
}

type Context struct {
	KnownCharts kubernetes.KnownCharts
	HelmClient  *kubernetes.HelmClient
}

func SetupCustomValidations(ctx Context) *CustomValidations {
	cv := CustomValidations{ctx: ctx}
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		utils.HandleError(v.RegisterValidation(KnownChart, cv.knownChart))
	}
	return &cv
}

func (cv *CustomValidations) ChartIsKnown(chartName string) bool {
	_, ok := cv.ctx.KnownCharts.ByName[chartName]
	return ok
}

func (cv *CustomValidations) ValidateEnvChart(env *model.Environment) (bool, error) {
	chartConfig := cv.ctx.KnownCharts.ByName[env.ChartName]
	chrt, err := chartConfig.LoadInstance(true)
	if err != nil {
		return false, err
	}
	env.AddChart(chrt)

	if env.Chart.Schema == nil {
		return true, nil
	}

	sch, err := jsonschema.CompileString(env.Chart.Name()+".sch.json", string(env.Chart.Schema))
	if err != nil {
		ics := catalystError.InvalidChartSchema{Err: errors.New(err)}
		return false, ics
	}

	if err = sch.Validate(env.Values()); err != nil {
		iev := catalystError.InvalidEnvValues{Err: errors.New(err)}
		return false, iev
	}

	return true, nil
}

// Verifies that the supplied pod and container are declared by the env's Helm release
func (cv *CustomValidations) ValidateContainer(
	env *model.Environment,
	podContainer service.StreamParams,
) error {
	pods, err := cv.ctx.HelmClient.GetTopLevelPods(env.ReleaseName)
	if err != nil {
		return err
	}
	relPods, err := cv.ctx.HelmClient.GetRelatedPods(env.ReleaseName)
	if err != nil {
		return err
	}
	// Unwrap related pods
	for _, relPod := range relPods {
		items, _ := utils.Get(relPod, "items")
		for _, pod := range items.([]any) {
			pods = append(pods, pod.(map[string]any))
		}
	}

	var podInfo any
	for _, pod := range pods {
		podLabels, _ := utils.Get(pod, "metadata", "labels")
		for label, value := range podLabels.(map[string]any) {
			if label == "app" && value == env.ReleaseName+"-"+podContainer.AppName {
				podInfo = pod
				break
			}
		}
	}
	if podInfo == nil {
		return catalystError.UnknownPod{
			Err: errors.Errorf(
				"environment with id '%d' does not declare a pod with label 'app={release_name}-%s'",
				env.Id, podContainer.AppName,
			),
		}
	}

	initContainersRaw, _ := utils.Get(podInfo, "spec", "initContainers")
	containersRaw, _ := utils.Get(podInfo, "spec", "containers")
	initContainers := initContainersRaw.([]any)
	containers := containersRaw.([]any)
	for _, container := range append(initContainers, containers...) {
		actualContainerName, _ := utils.Get(container, "name")
		if actualContainerName == podContainer.ContainerName {
			return nil
		}
	}
	return catalystError.UnknownContainer{
		Err: errors.Errorf(
			"environment with id '%d' does not declare a container with name '%s'",
			env.Id,
			podContainer.ContainerName,
		),
	}
}

func (cv *CustomValidations) knownChart(fl validator.FieldLevel) bool {
	chartName := fl.Field().String()
	return cv.ChartIsKnown(chartName)
}

func getUnknownChartError(valErr validator.FieldError) error {
	return errors.Errorf("unknown chart '%s'", valErr.Value())
}
