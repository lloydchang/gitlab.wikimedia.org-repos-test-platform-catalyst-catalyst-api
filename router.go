package main

import (
    "errors"
    "github.com/gin-gonic/gin"
    "github.com/go-playground/validator/v10"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "log"
    "net/http"
    "os"
    "strconv"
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

    authorized := router.Group("/api")
    if !skipAuth {
        authorized.Use(TokenAuth)
    }
    authorized.GET("/health", func(c *gin.Context) { c.Status(200) })
    authorized.POST("/environments", createEnv)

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
                    errs = append(errs, valErr.Error())
                }
            } else {
                errs = append(errs, unwrappedErr.Error())
            }
        }
        c.JSON(c.Writer.Status(), gin.H{"errors": errs})
    }
}

func createEnv(c *gin.Context) {
    var env model.Environment
    if err := c.BindJSON(&env); err != nil {
        c.AbortWithStatus(http.StatusBadRequest)
        return
    }

    if err := CreateEnvironmentAsync(&env); err != nil {
        if _, ok := err.(ClientError); ok {
            _ = c.AbortWithError(http.StatusBadRequest, err)
        } else {
            //TODO: We should look into adding a structured logging library/framework
            log.Printf("%v", err)
            c.AbortWithStatus(http.StatusInternalServerError)
        }
    } else {
        c.JSON(http.StatusAccepted, env)
    }
}
