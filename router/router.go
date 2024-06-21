package router

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/go-playground/validator/v10"

	"github.com/gin-gonic/gin"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/auth"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/crypto"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/validation"
)

var customValidator *validation.CustomValidations

type errorResponse struct {
	StatusCode int      `json:"statusCode"`
	StatusText string   `json:"statusText"`
	Details    []string `json:"details"`
}
type Router struct {
	kchrts kubernetes.KnownCharts
	hash   crypto.Hash
	auth   *auth.Auth
	envSvc *service.EnvironmentService
	ct     *service.Catalyst
}

func NewRouter(
	kchrts kubernetes.KnownCharts,
	hash crypto.Hash,
	auth *auth.Auth,
	envSvc *service.EnvironmentService,
	ct *service.Catalyst,
) *Router {
	return &Router{
		kchrts: kchrts,
		hash:   hash,
		auth:   auth,
		envSvc: envSvc,
		ct:     ct,
	}
}

func (r *Router) RunRouter(address string) {
	router := r.setUpRouter()
	err := router.Run(address)
	utils.HandleError(err)
}

func (r *Router) setUpRouter() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.Default()
	router.Use(addErrorsToResponse)
	router.Any("/healthz", func(c *gin.Context) { c.Status(200) })

	// Endpoints below in same order as openapi.yaml
	api := router.Group("/api")
	api.GET("/charts", r.getCharts)
	api.GET("/charts/:name", r.getChart)

	environments := api.Group("/environments")
	if !r.auth.SkipAuth() {
		// Note that middleware needs to be added before the regular handlers or it won't work
		environments.Use(r.auth.AuthenticateUser)
	}
	environments.GET("", r.getEnvs)
	environments.POST("", r.createEnv)
	environments.GET("/:id", r.getEnv)
	environments.DELETE("/:id", r.delEnv)
	environments.GET("/:id/logs", r.getEnvLogs)

	apiTokens := api.Group("/apiTokens")
	if !r.auth.SkipAuth() {
		// Note that middleware needs to be added before the regular handlers or it won't work
		apiTokens.Use(r.auth.AuthenticateAdmin)
	}
	apiTokens.GET("", r.getTokens)
	apiTokens.POST("", r.createToken)
	apiTokens.GET("/:id", r.getToken)

	customValidator = validation.SetupCustomValidations(validation.Context{
		KnownCharts: r.kchrts,
		EnvService:  r.envSvc,
	})

	return router
}

func (r *Router) createEnv(c *gin.Context) {
	var env model.Environment
	if err := c.BindJSON(&env); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	if _, err := customValidator.ValidateEnvParameters(&env); err != nil {
		handleError(c, err)
		return
	}

	if !r.auth.SkipAuth() {
		currTokenId, err := getAuthenticatedTokenId(c)
		if err != nil {
			handleError(c, err)
			return
		}
		if *currTokenId != auth.AdminId {
			env.OwnerId = currTokenId
		}
	}

	if err := r.ct.CreateEnvironmentAsync(&env); err != nil {
		handleError(c, err)
	} else {
		c.JSON(http.StatusAccepted, env)
	}
}

func (r *Router) getEnv(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := r.ct.GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	err = r.authorizeEnvAccess(c, env)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, env)
}

func (r *Router) delEnv(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := r.ct.GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	err = r.authorizeEnvAccess(c, env)
	if err != nil {
		handleError(c, err)
		return
	}
	err = r.ct.DeleteEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, "Environment successfully deleted")
}

func (r *Router) getEnvs(c *gin.Context) {
	currTokenId, err := getAuthenticatedTokenId(c)
	if err != nil {
		handleError(c, err)
		return
	}

	var envs *[]model.Environment
	if *currTokenId == auth.AdminId {
		envs, err = r.ct.GetAllEnvironments()
	} else {
		envs, err = r.ct.GetEnvironmentsByOwner(*currTokenId)
	}
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, envs)
}

func (r *Router) getEnvLogs(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := r.ct.GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}
	err = r.authorizeEnvAccess(c, env)
	if err != nil {
		handleError(c, err)
		return
	}
	logs, err := r.ct.GetEnvironmentLogs(id)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, logs)
}

func (r *Router) getCharts(c *gin.Context) {
	c.JSON(http.StatusOK, r.ct.GetCharts())
}

func (r *Router) getChart(c *gin.Context) {
	chartName := c.Param("name")
	if !customValidator.ChartIsKnown(chartName) {
		err := fmt.Errorf("unknown chart: %s", chartName)
		_ = c.AbortWithError(http.StatusNotFound, err)
		return
	}

	chartDetails, err := r.ct.GetChart(chartName)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, chartDetails)
}

func (r *Router) getTokens(c *gin.Context) {
	tokens, err := r.ct.GetTokens()
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, tokens)
}

func (r *Router) createToken(c *gin.Context) {
	var token model.Token
	if err := c.BindJSON(&token); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	if value, err := r.ct.CreateToken(&token); err != nil {
		handleError(c, err)
	} else {
		tokenResponse := model.TokenCreationResponse{
			Token: token,
			Value: value,
		}
		c.JSON(http.StatusCreated, tokenResponse)
	}
}

func (r *Router) getToken(c *gin.Context) {
	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}

	token, err := r.ct.GetToken(id)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, token)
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

func parseIdParam(c *gin.Context) (uint, error) {
	id, err := utils.ParseUint(c.Param("id"))
	if err != nil {
		return 0, catalystError.InvalidId{Err: err}
	}
	return id, nil
}

// TODO: Authorization should probably live somewhere else (I think it should probably be a
// separate middleware)

func (r *Router) authorizeEnvAccess(c *gin.Context, env *model.Environment) error {
	if r.auth.SkipAuth() {
		return nil
	}

	currTokenId, err := getAuthenticatedTokenId(c)
	if err != nil {
		return err
	}

	if *currTokenId == auth.AdminId || (env.OwnerId != nil && *currTokenId == *env.OwnerId) {
		return nil
	} else {
		return catalystError.Unauthorized{
			Err: fmt.Errorf("You do not have access to environment %d", env.Id),
		}
	}
}

func getAuthenticatedTokenId(c *gin.Context) (*uint, error) {
	if currTokenId, ok := c.Get("token.id"); !ok {
		return nil, errors.New("No authentication happened but was required")
	} else {
		currTokenIdUint := currTokenId.(uint)
		return &currTokenIdUint, nil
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
