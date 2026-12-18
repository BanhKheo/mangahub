package httpx

import (
	"github.com/gin-gonic/gin"

	"mangahub/backend/auth"
)

const claimsKey = "claims"

// SetIdentity records the claims of the token the middleware verified. The
// raw token is not kept: the services below trust these claims, so the
// token is verified once per request.
func SetIdentity(c *gin.Context, claims *auth.Claims) {
	c.Set(claimsKey, claims)
}

func Claims(c *gin.Context) (*auth.Claims, bool) {
	v, ok := c.Get(claimsKey)
	if !ok {
		return nil, false
	}
	claims, ok := v.(*auth.Claims)
	return claims, ok
}
