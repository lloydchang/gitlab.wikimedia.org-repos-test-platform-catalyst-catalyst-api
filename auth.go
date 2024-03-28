package main

import (
    "fmt"
    "github.com/gin-gonic/gin"
    "github.com/golang-jwt/jwt/v5"
    "net/http"
    "strings"
)

// JWK JSON Web Key
var JWK string

func TokenAuth(c *gin.Context) {
    tokenString := extractToken(c)
    if tokenString != "" {
        token, err := decodeJwt(tokenString)
        if err != nil {
            _ = c.AbortWithError(http.StatusUnauthorized, err)
        }
        if isInCatalystGroup(token) {
            c.Next()
        } else {
            c.AbortWithStatus(http.StatusUnauthorized)
        }
    } else {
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

func decodeJwt(tokenString string) (*jwt.Token, error) {
    return jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
        if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
        }
        return []byte(JWK), nil
    })
}

func isInCatalystGroup(token *jwt.Token) bool {
    claims, ok := token.Claims.(jwt.MapClaims)
    if token.Valid && ok {
        groups := claims["groups"].([]interface{})
        for _, group := range groups {
            if group == "project-catalyst" {
                return true
            }
        }
    }
    return false
}
