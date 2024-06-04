package validation

import (
	"encoding/json"
	"fmt"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"log"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/santhosh-tekuri/jsonschema/v5"
	"helm.sh/helm/v3/pkg/chart"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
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

func (cv *CustomValidations) ValidateEnvParameters(envValues *model.Object, chrt *chart.Chart) (bool, error) {
	sch, err := jsonschema.CompileString("values.json.schema", string(chrt.Schema))
	if err != nil {
		log.Fatalf("%#v", err)
	}

	if err = sch.Validate(envValues.AsMap()); err != nil {
		return false, err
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
