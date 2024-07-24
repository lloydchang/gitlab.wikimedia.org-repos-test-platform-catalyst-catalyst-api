package rest

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

func parseIdParam(c *gin.Context) (uint, error) {
	id, err := utils.ParseUint(c.Param("id"))
	if err != nil {
		return 0, catalystError.InvalidId{Err: err}
	}
	return id, nil
}

func parseStreamQueryParam(streamParam string) (string, string, error) {
	appContainer := strings.Split(streamParam, "/")
	if len(appContainer) != 2 || len(appContainer[0]) < 1 || len(appContainer[1]) < 1 {
		return "", "", catalystError.InvalidQueryParam{
			Err: fmt.Errorf("could not parse app name and container name from stream parameter '%s'", streamParam),
		}
	}

	return appContainer[0], appContainer[1], nil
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
	} else if _, ok := err.(catalystError.Unauthenticated); ok {
		_ = c.AbortWithError(http.StatusUnauthorized, err)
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
