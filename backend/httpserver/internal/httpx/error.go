package httpx

import "github.com/gin-gonic/gin"

type errorBody struct {
	Error string `json:"error"`
}

func Fail(c *gin.Context, code int, msg string) {
	c.JSON(code, errorBody{Error: msg})
}

func Abort(c *gin.Context, code int, msg string) {
	c.AbortWithStatusJSON(code, errorBody{Error: msg})
}
