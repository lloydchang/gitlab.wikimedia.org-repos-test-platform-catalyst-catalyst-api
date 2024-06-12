package main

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
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
)

const tokenPrefix = "ApiToken"

var baseTokenFormat = `-\w{8}-\w{4}-\w{4}-\w{4}-\w{12}$`

// id-uuid (e.g. 3-550e8400-e29b-41d4-a716-446655440000)
var userTokenFormat = regexp.MustCompile(`^\d+` + baseTokenFormat)
var adminTokenFormat = regexp.MustCompile(`^1+` + baseTokenFormat)
var adminToken = os.Getenv("ADMIN_TOKEN")

func VerifyAdminToken() {
	if !SkipAuth() && !adminTokenFormat.MatchString(adminToken) {
		panic(fmt.Sprintf(`"%s" is not a valid admin token`, adminToken))
	}
}

// SkipAuth Useful for dev
func SkipAuth() bool {
	skipAuth, err := strconv.ParseBool(utils.GetEnv("SKIP_AUTH", "false"))
	utils.HandleError(err)

	return skipAuth
}

func AdminAccess(c *gin.Context) {
	token, ok := extractToken(c)
	if !ok {
		handleNonValidToken(c)
		return
	}

	if token == adminToken {
		return
	}

	tokenParts := strings.SplitN(token, "-", 2)
	tokenId, _ := strconv.ParseUint(tokenParts[0], 10, 64)
	tokenEntry, err := GetToken(uint(tokenId))
	if err != nil {
		if _, ok = err.(catalystError.UnknownEntry); ok {
			handleNonValidToken(c)
		} else {
			log.Printf("%v", err)
			c.AbortWithStatus(http.StatusInternalServerError)
		}
		return
	}

	if HashFunction.Match(token, tokenEntry.EncodedHash) {
		err = fmt.Errorf("Admin access required")
		_ = c.AbortWithError(http.StatusForbidden, err)
	} else {
		handleNonValidToken(c)
	}
}

func UserAccess(c *gin.Context) {
	token, ok := extractToken(c)
	if !ok {
		handleNonValidToken(c)
		return
	}

	if token == adminToken {
		return
	}

	tokenParts := strings.SplitN(token, "-", 2)
	tokenId, _ := strconv.ParseUint(tokenParts[0], 10, 64)
	tokenEntry, err := GetToken(uint(tokenId))

	if err != nil {
		if _, ok = err.(catalystError.UnknownEntry); ok {
			handleNonValidToken(c)
		} else {
			log.Printf("%v", err)
			c.AbortWithStatus(http.StatusInternalServerError)
		}
		return
	}

	if HashFunction.Match(token, tokenEntry.EncodedHash) {
		c.Set("ownerID", tokenParts[0])
		return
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
