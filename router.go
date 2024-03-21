package main

import (
    "github.com/gin-gonic/gin"
    "gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/backend/kubernetes"
    "net/http"
)

const Prefix = "/api/"

func deployChart(c *gin.Context) {
    kubernetes.DeployChart("mediawiki")
    c.Status(http.StatusAccepted)
}

func setUpRouter() *gin.Engine {
    router := gin.Default()
    router.GET(Prefix+"/health", func(c *gin.Context) { c.Status(200) })
    router.POST(Prefix+"/environments", deployChart)
    return router
}

func RunRouter(address string) {
    router := setUpRouter()
    router.Run(address)
}
