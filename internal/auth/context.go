// Package auth 的 Gin Context 存取工具。
package auth

import "github.com/gin-gonic/gin"

const principalKey = "principal"

// SetPrincipal 把已验证的 Principal 存入 gin.Context。
// 中间件调用，Handler 通过 GetPrincipal 取出。
func SetPrincipal(c *gin.Context, p *Principal) {
	c.Set(principalKey, p)
}

// GetPrincipal 从 gin.Context 取出 Principal。
// 返回 ErrPrincipalNotFound 时说明请求未通过认证中间件。
func GetPrincipal(c *gin.Context) (*Principal, error) {
	v, ok := c.Get(principalKey)
	if !ok {
		return nil, ErrPrincipalNotFound
	}
	p, ok := v.(*Principal)
	if !ok {
		return nil, ErrPrincipalNotFound
	}
	return p, nil
}
