package auth

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/catalystError"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/crypto"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/service"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

const AdminId uint = 0
const tokenPrefix = "ApiToken"

var baseTokenFormat = `-\w{8}-\w{4}-\w{4}-\w{4}-\w{12}$`

// id-uuid (e.g. 3-550e8400-e29b-41d4-a716-446655440000)
var userTokenFormat = regexp.MustCompile(`^\d+` + baseTokenFormat)
var adminTokenFormat = regexp.MustCompile(fmt.Sprintf(`^%d%s`, AdminId, baseTokenFormat))
var adminToken string

type Auth struct {
	hash crypto.Hash
	ct   *service.Catalyst
}

func NewAuth(hash crypto.Hash, ct *service.Catalyst) *Auth {
	adminToken = os.Getenv("ADMIN_TOKEN")
	return &Auth{
		hash: hash,
		ct:   ct,
	}
}

func (a *Auth) VerifyAdminToken() {
	if !a.SkipAuth() && !adminTokenFormat.MatchString(adminToken) {
		panic(fmt.Sprintf(`"%s" is not a valid admin token`, adminToken))
	}
}

// SkipAuth Useful for dev
func (a *Auth) SkipAuth() bool {
	skipAuth, err := strconv.ParseBool(utils.GetEnv("SKIP_AUTH", "false"))
	utils.HandleError(err)

	return skipAuth
}

func (a *Auth) AuthenticateAdmin(c *gin.Context) {
	handleReqToken := func(_ uint) {
		err := fmt.Errorf("Admin access required")
		_ = c.AbortWithError(http.StatusForbidden, err)
	}

	a.authenticate(c, handleReqToken)
}

func (a *Auth) AuthenticateUser(c *gin.Context) {
	handleReqToken := func(reqTokenId uint) {
		c.Set("token.id", reqTokenId)
	}

	a.authenticate(c, handleReqToken)
}

func (a *Auth) authenticate(c *gin.Context, tokenHandler func(uint)) {
	token, ok := extractToken(c)
	if !ok {
		handleNonValidToken(c)
		return
	}

	if token == adminToken {
		c.Set("token.id", AdminId)
		return
	}

	tokenParts := strings.SplitN(token, "-", 2)
	tokenId, _ := utils.ParseUint(tokenParts[0])
	tokenEntry, err := a.ct.GetToken(tokenId)
	if err != nil {
		if _, ok = err.(catalystError.UnknownEntry); ok {
			handleNonValidToken(c)
		} else {
			log.Printf("%v", err)
			c.AbortWithStatus(http.StatusInternalServerError)
		}
		return
	}

	if a.hash.Match(token, tokenEntry.EncodedHash) {
		tokenHandler(tokenId)
	} else {
		handleNonValidToken(c)
	}
}

func extractToken(c *gin.Context) (string, bool) {
	authHeader := c.Request.Header.Get("Authorization")
	headerParts := strings.Split(authHeader, " ")
	if len(headerParts) != 2 || headerParts[0] != tokenPrefix {
		return "", false
	}

	reqToken := headerParts[1]
	if !userTokenFormat.MatchString(reqToken) {
		return "", false
	}
	return reqToken, true
}

func handleNonValidToken(c *gin.Context) {
	err := fmt.Errorf("Invalid or no ApiToken provided")
	_ = c.AbortWithError(http.StatusUnauthorized, err)
}
