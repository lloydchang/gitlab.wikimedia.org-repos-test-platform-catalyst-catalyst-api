package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/validation"
)

var customValidator *validation.CustomValidations

type errorResponse struct {
	StatusCode int      `json:"statusCode"`
	StatusText string   `json:"statusText"`
	Details    []string `json:"details"`
}

func RunRouter(address string) {
	router := setUpRouter()
	err := router.Run(address)
	utils.HandleError(err)
}

func setUpRouter() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.Default()
	router.Use(addErrorsToResponse)
	router.Any("/healthz", func(c *gin.Context) { c.Status(200) })

	// Endpoints below in same order as openapi.yaml
	api := router.Group("/api")
	api.GET("/charts", getCharts)
	api.GET("/charts/:name", getChart)

	environments := api.Group("/environments")
	if !SkipAuth() {
		// Note that middleware needs to be added before the regular handlers or it won't work
		environments.Use(AuthenticateUser)
	}
	environments.GET("", getEnvs)
	environments.POST("", createEnv)
	environments.GET("/:id", getEnv)
	environments.DELETE("/:id", delEnv)
	environments.GET("/:id/logs", getEnvLogs)

	apiTokens := api.Group("/apiTokens")
	if !SkipAuth() {
		// Note that middleware needs to be added before the regular handlers or it won't work
		apiTokens.Use(AuthenticateAdmin)
	}
	apiTokens.GET("", getTokens)
	apiTokens.POST("", createToken)
	apiTokens.GET("/:id", getToken)

	customValidator = validation.SetupCustomValidations(validation.Context{
		KnownCharts: KnownCharts,
		EnvService:  EnvService,
	})

	return router
}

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
	if _, err := customValidator.ValidateEnvParameters(&env); err != nil {
		handleError(c, err)
		return
	}

	if !SkipAuth() {
		currTokenId, err := getAuthenticatedTokenId(c)
		if err != nil {
			handleError(c, err)
			return
		}
		if currTokenId != AdminId {
			env.OwnerId = &currTokenId
		}
	}

	if err := CreateEnvironmentAsync(&env); err != nil {
		handleError(c, err)
	} else {
		c.JSON(http.StatusAccepted, env)
	}
}

func getEnv(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	err = authorizeEnvAccess(c, env)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, env)
}

func delEnv(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	err = authorizeEnvAccess(c, env)
	if err != nil {
		handleError(c, err)
		return
	}
	err = DeleteEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, "Environment successfully deleted")
}

func getEnvs(c *gin.Context) {
	currTokenId, err := getAuthenticatedTokenId(c)
	if err != nil {
		handleError(c, err)
		return
	}
	envs, err := GetEnvironmentsByOwner(currTokenId)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, envs)
}

func getEnvLogs(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	err = authorizeEnvAccess(c, env)
	if err != nil {
		handleError(c, err)
		return
	}
	logs, err := GetEnvironmentLogs(id)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, logs)
}

func getCharts(c *gin.Context) {
	c.JSON(http.StatusOK, GetCharts())
}

func getChart(c *gin.Context) {
	chartName := c.Param("name")
	if !customValidator.ChartIsKnown(chartName) {
		err := fmt.Errorf("unknown chart: %s", chartName)
		_ = c.AbortWithError(http.StatusNotFound, err)
		return
	}

	chartDetails, err := GetChart(chartName)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, chartDetails)
}

func getTokens(c *gin.Context) {
	tokens, err := GetTokens()
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, tokens)
}

func createToken(c *gin.Context) {
	var token model.Token
	if err := c.BindJSON(&token); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	if value, err := CreateToken(&token); err != nil {
		handleError(c, err)
	} else {
		tokenResponse := model.TokenCreationResponse{
			Token: token,
			Value: value,
		}
		c.JSON(http.StatusCreated, tokenResponse)
	}
}

func getToken(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}

	token, err := GetToken(id)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, token)
}

func parseIdParam(c *gin.Context) (uint, error) {
	id, err := utils.ParseUint(c.Param("id"))
	if err != nil {
		return 0, catalystError.InvalidId{Err: err}
	}
	return id, nil
}

// TODO: Authorization should probably live somewhere else (I think it should probably be a
// separate middleware)

func authorizeEnvAccess(c *gin.Context, env *model.Environment) error {
	if SkipAuth() {
		return nil
	}

	currTokenId, err := getAuthenticatedTokenId(c)
	if err != nil {
		return err
	}

	if currTokenId == AdminId || (env.OwnerId != nil && currTokenId == *env.OwnerId) {
		return nil
	} else {
		return catalystError.Unauthorized{
			Err: fmt.Errorf("You do not have access to environment %d", env.ID),
		}
	}
}

func getAuthenticatedTokenId(c *gin.Context) (uint, error) {
	if currTokenId, ok := c.Get("token.id"); !ok {
		return 0, errors.New("No authentication happened but was required")
	} else {
		return currTokenId.(uint), nil
	}
}

func handleError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	if _, ok := err.(catalystError.DeletedEntry); ok {
		_ = c.AbortWithError(http.StatusGone, err)
	} else if _, ok := err.(catalystError.UnknownEntry); ok {
		_ = c.AbortWithError(http.StatusNotFound, err)
	} else if _, ok := err.(catalystError.InvalidRequestData); ok {
		_ = c.AbortWithError(http.StatusUnprocessableEntity, err)
	} else if _, ok := err.(catalystError.Unauthorized); ok {
		_ = c.AbortWithError(http.StatusForbidden, err)
	} else if _, ok := err.(catalystError.ClientError); ok {
		_ = c.AbortWithError(http.StatusBadRequest, err)
	} else {
		//TODO: We should look into adding a structured logging library/framework
		log.Printf("%v", err)
		c.AbortWithStatus(http.StatusInternalServerError)
	}
}
