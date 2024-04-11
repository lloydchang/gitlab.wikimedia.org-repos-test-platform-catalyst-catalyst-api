package validation

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

type CustomValidations struct {
	// Field:Tag -> error message
	ValidationErrors map[string]error

	ctx Context
}

type Context struct {
	KnownCharts kubernetes.KnownCharts
}

func SetupCustomValidations(ctx Context) *CustomValidations {
	cv := CustomValidations{
		ValidationErrors: map[string]error{},
		ctx:              ctx,
	}
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		utils.HandleError(v.RegisterValidation("knownchart", cv.knownChart))
		utils.HandleError(v.RegisterValidation("validvalues", cv.validEnvValues))
	}

	return &cv
}

func (cv *CustomValidations) knownChart(fl validator.FieldLevel) bool {
	chartName := fl.Field().String()
	if _, ok := cv.ctx.KnownCharts.ByName[chartName]; !ok {
		cv.ValidationErrors[customErrKey(fl)] = fmt.Errorf("unknown chart '%s'", chartName)
		return false
	}

	return true
}

func (cv *CustomValidations) validEnvValues(fl validator.FieldLevel) bool {
	if _, ok := fl.Field().Interface().(json.RawMessage); !ok {
		cv.ValidationErrors[customErrKey(fl)] = fmt.Errorf("field '%s' is not a valid JSON object", fl.FieldName())
		return false
	}

	return true
}

func customErrKey(fl validator.FieldLevel) string {
	return fmt.Sprintf("%s:%s", fl.FieldName(), fl.GetTag())
}
