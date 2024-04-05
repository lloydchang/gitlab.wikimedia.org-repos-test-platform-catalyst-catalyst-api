package main

import (
    "github.com/gin-gonic/gin"
    "net/http"
    "strings"
)

// Token Basic shared token
var Token string

func TokenAuth(c *gin.Context) {
    if extractToken(c) != Token {
        c.AbortWithStatus(http.StatusUnauthorized)
    }
}

func extractToken(c *gin.Context) string {
    authHeader := c.Request.Header.Get("Authorization")
    headerParts := strings.Split(authHeader, " ")
    if len(headerParts) == 2 && headerParts[0] == "ApiKey" {
        return headerParts[1]
    }
    return ""
}
