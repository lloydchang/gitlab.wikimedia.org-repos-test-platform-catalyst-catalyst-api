package main

import (
    "github.com/gin-gonic/gin"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
    "net/http"
)

const Prefix = "/api/"

func RunRouter(address string) {
    router := setUpRouter()

    err := router.Run(address)
    utils.HandleError(err)
}

func setUpRouter() *gin.Engine {
    router := gin.Default()
    router.GET(Prefix+"/health", func(c *gin.Context) { c.Status(200) })
    router.POST(Prefix+"/environments", createEnv)
    return router
}

func createEnv(c *gin.Context) {
    var env model.Environment
    if err := c.BindJSON(&env); err != nil {
        c.AbortWithStatus(http.StatusBadRequest)
        return
    }

    if err := CreateEnvironmentAsync(&env); err != nil {
        if _, ok := err.(DuplicateEnv); ok {
            _ = c.AbortWithError(http.StatusBadRequest, err)
        } else {
            c.AbortWithStatus(http.StatusInternalServerError)
        }
    } else {
        c.JSON(http.StatusAccepted, env)
    }
}
