package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/validation"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

func RunRouter(address string) {
	router := setUpRouter()
	err := router.Run(address)
	utils.HandleError(err)
}

func setUpRouter() *gin.Engine {
	Token = os.Getenv("AUTH_TOKEN")
	// Useful for dev
	skipAuth, err := strconv.ParseBool(utils.GetEnv("SKIP_AUTH", "false"))
	utils.HandleError(err)

	gin.SetMode(gin.ReleaseMode)
	router := gin.Default()
	router.Use(addErrorsToResponse)
	router.GET("/healthz", func(c *gin.Context) { c.Status(200) })

	authorized := router.Group("/api")
	if !skipAuth {
		authorized.Use(TokenAuth)
	}
	authorized.GET("/environments/:id", getEnv)
	authorized.GET("/environments", getEnvs)
	authorized.POST("/environments", createEnv)
	authorized.GET("/charts", getCharts)
	authorized.DELETE("/environments/:id", delEnv)
	authorized.GET("/environments/:id/logs", getLogs)

	validation.SetupCustomValidations(validation.Context{
		KnownCharts: KnownCharts,
	})

	return router
}

type errorResponse struct {
	StatusCode int      `json:"statusCode"`
	StatusText string   `json:"statusText"`
	Details    []string `json:"details"`
}

type InvalidIDError struct {
	error
}

func (de InvalidIDError) isClientError() {}

func addErrorsToResponse(c *gin.Context) {
	c.Next()

	if len(c.Errors) > 0 {
		var errs []string
		for _, err := range c.Errors {
			unwrappedErr := err.Err
			var valErrors validator.ValidationErrors
			if errors.As(unwrappedErr, &valErrors) {
				for _, valErr := range valErrors {
					if errFunc, ok := validation.CustomErrors[valErr.Tag()]; ok {
						errs = append(errs, errFunc(valErr).Error())
					} else {
						errs = append(errs, valErr.Error())
					}
				}
			} else {
				errs = append(errs, unwrappedErr.Error())
			}
		}

		errorResponse := errorResponse{
			StatusCode: c.Writer.Status(),
			StatusText: http.StatusText(c.Writer.Status()),
			Details:    errs,
		}

		c.JSON(c.Writer.Status(), errorResponse)
	}
}

func createEnv(c *gin.Context) {
	var env model.Environment
	if err := c.BindJSON(&env); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	env.ValuesAsObject = model.JSON(env.Values).AsObject()

	if err := CreateEnvironmentAsync(&env); err != nil {
		handleCatalystError(c, err)
	} else {
		c.JSON(http.StatusAccepted, env)
	}
}

func parseIDParam(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return id, InvalidIDError{err}
	}
	return id, nil
}

func getEnv(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		handleCatalystError(c, err)
		return
	}
	env, err := GetEnvironment(id)
	if err != nil {
		handleCatalystError(c, err)
		return
	}
	c.JSON(http.StatusOK, env)
}

func delEnv(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		handleCatalystError(c, err)
		return
	}
	err = DeleteEnvironment(id)
	if err != nil {
		handleCatalystError(c, err)
		return
	}
	c.JSON(http.StatusOK, "Environment successfully deleted")
}

func getEnvs(c *gin.Context) {
	envs, err := GetEnvironments()
	if err != nil {
		handleCatalystError(c, err)
	}
	c.JSON(http.StatusOK, envs)
}

func getLogs(c *gin.Context) {
	client, namespace := kubernetes.GetClientDetails()
	id, err := parseIDParam(c)
	if err != nil {
		handleCatalystError(c, err)
		return
	}
	logs, err := GetLogs(client, namespace, id)
	if err != nil {
		handleCatalystError(c, err)
	}
	c.JSON(http.StatusOK, logs)
}

func getCharts(c *gin.Context) {
	c.JSON(http.StatusOK, GetCharts())
}

func handleCatalystError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	if _, ok := err.(DeletedEnv); ok {
		_ = c.AbortWithError(http.StatusGone, err)
	} else if _, ok := err.(EnvNotFound); ok {
		_ = c.AbortWithError(http.StatusNotFound, err)
	} else if _, ok := err.(ClientError); ok {
		_ = c.AbortWithError(http.StatusBadRequest, err)
	} else {
		//TODO: We should look into adding a structured logging library/framework
		log.Printf("%v", err)
		c.AbortWithStatus(http.StatusInternalServerError)
	}
}
