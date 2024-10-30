package validation

import (
	"encoding/json"
	"fmt"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/santhosh-tekuri/jsonschema/v5"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

const KnownChart = "knownchart"
const ValidValues = "validvalues"

type customErrorFunc func(validator.FieldError) error

var CustomErrors = map[string]customErrorFunc{
	KnownChart:  getUnknownChartError,
	ValidValues: getNonValidEnvValuesError,
}

type CustomValidations struct {
	ctx Context
}

type Context struct {
	KnownCharts kubernetes.KnownCharts
	EnvService  *service.EnvironmentService
}

func SetupCustomValidations(ctx Context) *CustomValidations {
	cv := CustomValidations{ctx: ctx}
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		utils.HandleError(v.RegisterValidation(KnownChart, cv.knownChart))
		utils.HandleError(v.RegisterValidation(ValidValues, cv.validEnvValues))
	}
	return &cv
}

func (cv *CustomValidations) ChartIsKnown(chartName string) bool {
	_, ok := cv.ctx.KnownCharts.ByName[chartName]
	return ok
}

func (cv *CustomValidations) ValidateEnvParameters(env *model.Environment) (bool, error) {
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
		ics := catalystError.InvalidChartSchema{Err: err}
		return false, ics
	}

	if err = sch.Validate(env.Chart.Values); err != nil {
		iev := catalystError.InvalidEnvValues{Err: err}
		return false, iev
	}

	return true, nil
}

func (cv *CustomValidations) knownChart(fl validator.FieldLevel) bool {
	chartName := fl.Field().String()
	return cv.ChartIsKnown(chartName)
}

func getUnknownChartError(valErr validator.FieldError) error {
	return fmt.Errorf("unknown chart '%s'", valErr.Value())
}

func (cv *CustomValidations) validEnvValues(fl validator.FieldLevel) bool {
	obj, ok := fl.Field().Interface().(json.RawMessage)
	return ok && model.AsObject(obj).Err == nil
}

func getNonValidEnvValuesError(valErr validator.FieldError) error {
	return fmt.Errorf("field '%s' is not a valid JSON object", valErr.Field())
}
