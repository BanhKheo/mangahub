package httpx

import (
	"github.com/gin-gonic/gin"

	"mangahub/backend/auth"
)

const (
	claimsKey = "claims"
	tokenKey  = "token"
)

func SetIdentity(c *gin.Context, claims *auth.Claims, token string) {
	c.Set(claimsKey, claims)
	c.Set(tokenKey, token)
}

func Claims(c *gin.Context) (*auth.Claims, bool) {
	v, ok := c.Get(claimsKey)
	if !ok {
		return nil, false
	}
	claims, ok := v.(*auth.Claims)
	return claims, ok
}
