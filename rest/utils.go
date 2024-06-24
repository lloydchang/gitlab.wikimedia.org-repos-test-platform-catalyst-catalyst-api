package rest

import (
	"log"
	"net/http"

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
