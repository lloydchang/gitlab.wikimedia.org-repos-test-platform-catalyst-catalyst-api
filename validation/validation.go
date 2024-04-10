package validation

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"strings"
)

type CustomValidations struct {
	// Field:Tag -> error message
	ValidationErrors map[string]error

	domainForChecks string
}

func SetupCustomValidations(domain string) *CustomValidations {
	cv := CustomValidations{
		ValidationErrors: map[string]error{},
		domainForChecks:  domain,
	}
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		utils.HandleError(v.RegisterValidation("validvalues", cv.validEnvValues))
	}

	return &cv
}

func (cv *CustomValidations) validEnvValues(fl validator.FieldLevel) bool {
	customErrKey := fmt.Sprintf("%s:%s", fl.FieldName(), fl.GetTag())

	var values json.RawMessage
	var ok bool
	if values, ok = fl.Field().Interface().(json.RawMessage); !ok {
		cv.ValidationErrors[customErrKey] = fmt.Errorf("field '%s' is not a valid JSON object", fl.FieldName())
		return false
	}

	valuesObj := model.JSON(values).AsObject()
	errLoc := fmt.Sprintf("In field '%s': ", fl.FieldName())
	coreIngress, err := valuesObj.Get("mediawikiCore").GetVal("ingress")
	if err != nil {
		cv.ValidationErrors[customErrKey] = fmt.Errorf(errLoc+"%s", err)
		return false
	}

	if !strings.HasSuffix(coreIngress, cv.domainForChecks) {
		err = fmt.Errorf("ingress %s does not belong to domain %s", coreIngress, cv.domainForChecks)
		cv.ValidationErrors[customErrKey] = fmt.Errorf(errLoc+"%s", err)
		return false
	}

	return true
}
