package rest

import (
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
)

type Access struct {
	ct *service.Catalyst
}

func NewAccess(ct *service.Catalyst) *Access {
	return &Access{
		ct: ct,
	}
}

func (a *Access) AuthorizeEnvAccess(c *gin.Context) {
	currTokenId, err := GetAuthenticatedTokenId(c)
	if err != nil {
		handleError(c, err)
		return
	}

	if *currTokenId == AdminId {
		return
	}

	id, err := parseIdParam(c)
	if err != nil {
		handleError(c, err)
		return
	}
	env, err := a.ct.GetEnvironment(id)
	if err != nil {
		handleError(c, err)
		return
	}

	if env.OwnerId != nil && *currTokenId == *env.OwnerId {
		return
	} else {
		err = catalystError.Unauthorized{
			Err: fmt.Errorf("You do not have access to environment %d", env.Id),
		}
		handleError(c, err)
	}
}

func GetAuthenticatedTokenId(c *gin.Context) (*uint, error) {
	if currTokenId, ok := c.Get("token.id"); !ok {
		return nil, errors.New("No authentication happened but was required")
	} else {
		currTokenIdUint := currTokenId.(uint)
		return &currTokenIdUint, nil
	}
}
