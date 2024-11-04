package rest

import (
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strings"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"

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

func parseStreamQueryParam(streamParam string) (service.StreamParams, error) {
	appContainer := strings.Split(streamParam, "/")
	if len(appContainer) != 2 || len(appContainer[0]) < 1 || len(appContainer[1]) < 1 {
		return service.StreamParams{}, catalystError.InvalidQueryParam{
			Err: fmt.Errorf("could not parse app name and container name from stream parameter '%s'", streamParam),
		}
	}

	return service.StreamParams{AppName: appContainer[0], ContainerName: appContainer[1]}, nil
}

func handleError(c *gin.Context, err error) {
	if err == nil {
		return
	}

	switch err.(type) {
	case catalystError.DeletedEntry:
		_ = c.AbortWithError(http.StatusGone, err)
	case catalystError.UnknownEntry:
		_ = c.AbortWithError(http.StatusNotFound, err)
	case catalystError.InvalidRequestData:
		_ = c.AbortWithError(http.StatusUnprocessableEntity, err)
	case catalystError.Unauthenticated:
		_ = c.AbortWithError(http.StatusUnauthorized, err)
	case catalystError.Unauthorized:
		_ = c.AbortWithError(http.StatusForbidden, err)
	case catalystError.ClientError:
		_ = c.AbortWithError(http.StatusBadRequest, err)
	case catalystError.ContainerNotStarted:
		_ = c.AbortWithError(http.StatusServiceUnavailable, err)
	default:
		//TODO: It would be interesting to look into any library options to use an MDC (Mapped
		// Diagnostic Context) here. An MDC could be used to enrich the log with useful info:
		// affected environment, node, etc
		log.Println(err, "\n", string(debug.Stack()))
		c.AbortWithStatus(http.StatusInternalServerError)
	}
}
