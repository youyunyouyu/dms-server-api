// Package service 封装 openauth 模块业务逻辑。
//
// OAuth2 Client Credentials 最简实现（RFC 6749 §4.4）。
//
// 设计要点：
//   - 主体是 application（不是 user 也不是 device）
//   - Token Audience = "open-api"（与其他三端隔离）
//   - Principal.Scopes 承载 OAuth scope
//   - 正式接入时应查 open_api_apps 表，scaffold 阶段硬编码一个 demo app
//   - scope 必须是该 app 已授权 scope 的子集（白名单校验）
package service

import (
	"context"
	"errors"
	"strings"

	"github.com/youyun/dms-server-api/internal/auth"
	openmodel "github.com/youyun/dms-server-api/modules/openauth/model"
)

// demoApps scaffold 阶段硬编码的开放应用。
// 正式阶段替换为 open_api_apps 表查询。
var demoApps = map[string]appEntry{
	"demo-client": {
		clientSecret: "demo-secret-change-me",
		allowedScopes: []string{"devices:read", "devices:write", "commands:send", "orders:read"},
	},
}

type appEntry struct {
	clientSecret  string
	allowedScopes []string // 该 app 被授权的 scope 白名单
}

var (
	ErrInvalidClient       = errors.New("invalid client_id or client_secret")
	ErrScopeNotAllowed     = errors.New("requested scope is not allowed for this client")
	ErrServiceUnavailable  = errors.New("open auth service is unavailable")
)

// Service 封装 OAuth2 Client Credentials 业务逻辑。
type Service struct {
	jwt *auth.Manager
}

func New(jwt *auth.Manager) *Service { return &Service{jwt: jwt} }

// IssueToken 处理 OAuth2 Client Credentials 请求。
//
// 流程：验证 client → scope 白名单校验 → 签发 open-api audience token。
func (s *Service) IssueToken(ctx context.Context, req openmodel.TokenRequest) (*openmodel.TokenResponse, error) {
	// 1. 验证 client
	app, ok := demoApps[req.ClientID]
	if !ok {
		return nil, ErrInvalidClient
	}
	if app.clientSecret != req.ClientSecret {
		return nil, ErrInvalidClient
	}

	// 2. 解析 scope
	var requestedScopes []string
	if req.Scope != "" {
		for _, s := range strings.Split(req.Scope, " ") {
			if s != "" {
				requestedScopes = append(requestedScopes, s)
			}
		}
	}

	// 3. scope 白名单校验：请求 scope 必须是 app 授权 scope 的子集
	for _, rs := range requestedScopes {
		if !containsScope(app.allowedScopes, rs) {
			return nil, ErrScopeNotAllowed
		}
	}
	// 如果没指定 scope，默认给全量授权 scope
	if len(requestedScopes) == 0 {
		requestedScopes = app.allowedScopes
	}

	// 4. 签发 token
	principal := auth.Principal{
		ID:       req.ClientID,
		Type:     "application",
		Audience: auth.AudienceOpenAPI,
		Scopes:   requestedScopes,
	}
	tokenPair, err := s.jwt.SignAccess(principal)
	if err != nil {
		return nil, err
	}

	return &openmodel.TokenResponse{
		AccessToken: tokenPair, // SignAccess 返回 string
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.jwt.AccessTTL().Seconds()),
		Scope:       strings.Join(requestedScopes, " "),
	}, nil
}

// IssueTokenPair 返回 access + refresh token（可选，Open API 通常只用 access）。
func (s *Service) IssueTokenPair(ctx context.Context, req openmodel.TokenRequest) (*auth.TokenPair, error) {
	// 复用同一条链路 —— scope 校验在 IssueToken 内部已完成
	resp, err := s.IssueToken(ctx, req)
	if err != nil {
		return nil, err
	}
	// IssueToken 只用 SignAccess，这里手动补 refresh
	principal := auth.Principal{
		ID:       req.ClientID,
		Type:     "application",
		Audience: auth.AudienceOpenAPI,
		Scopes:   strings.Split(resp.Scope, " "),
	}
	return s.jwt.SignPair(principal)
}

func containsScope(allowed []string, target string) bool {
	for _, s := range allowed {
		if s == target {
			return true
		}
	}
	return false
}
