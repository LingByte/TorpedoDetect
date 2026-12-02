// Copyright (c) 2026 lingbyte. All rights reserved.

package middlewares

import (
	"strings"

	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
)

// APIToken returns a middleware that requires Bearer token when token is non-empty.
func APIToken(token string) gin.HandlerFunc {
	token = strings.TrimSpace(token)
	return func(c *gin.Context) {
		if token == "" {
			c.Next()
			return
		}
		h := c.GetHeader("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(h, prefix) || strings.TrimSpace(h[len(prefix):]) != token {
			respgin.FailWithCode(c, response.CodeUnauthorized, "需要有效的 API Token（Authorization: Bearer …）", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
