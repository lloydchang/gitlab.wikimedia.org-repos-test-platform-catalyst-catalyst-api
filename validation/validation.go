package validation

import (
	"encoding/json"
	"fmt"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v5"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/chart/loader"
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

func (cv *CustomValidations) knownChart(fl validator.FieldLevel) bool {
	chartName := fl.Field().String()
	return cv.ChartIsKnown(chartName)
}

func getUnknownChartError(valErr validator.FieldError) error {
	return fmt.Errorf("unknown chart '%s'", valErr.Value())
}

func (cv *CustomValidations) validEnvValues(fl validator.FieldLevel) bool {
	obj, ok := fl.Field().Interface().(json.RawMessage)
	if !ok {
		return ok && model.AsObject(obj).Err == nil
	}
	chart := cv.ctx.KnownCharts.Charts[0]
	chartPath, err := chart.Download()
	if err != nil {
		return false
	}

	chrt, err := loader.Load(chartPath)
	if err != nil {
		return false
	}

	if len(model.AsObject(obj).ObjImpl) > 0 {
		envValues := model.Object{
			ObjImpl: chrt.Values,
			Err:     nil,
		}
		envValues.DeepMerge(model.AsObject(obj))
		sch, err := jsonschema.CompileString("values.json.schema", string(chrt.Schema))
		if err != nil {
			return false
		}

		err = sch.Validate(envValues.AsMap())
		if err != nil {
			return false
		}
	}
	return true
}

func getNonValidEnvValuesError(valErr validator.FieldError) error {
	return fmt.Errorf("field '%s' is not a valid JSON object", valErr.Field())
}
