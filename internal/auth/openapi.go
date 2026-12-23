package auth

// OpenAPIClaims 是开放平台（open-api）身份 Claims。
//
// 只承载开放平台必需的身份信息：
//   - 应用主体 sub
//   - API Key ID
//   - API 授权范围 Scopes
type OpenAPIClaims struct {
	BaseClaims

	KeyID  string   `json:"key_id"`
	Scopes []string `json:"scopes,omitempty"`
}

// 编译期断言：OpenAPIClaims 满足 Claims 接口。
var _ Claims = (*OpenAPIClaims)(nil)

func (c *OpenAPIClaims) base() BaseClaims    { return c.BaseClaims }
func (c *OpenAPIClaims) setBase(b BaseClaims) { c.BaseClaims = b }
func (c *OpenAPIClaims) requiredOK() error   { return nil }

// HasScope 检查开放平台主体是否拥有指定 scope。
func (c *OpenAPIClaims) HasScope(scope string) bool {
	for _, s := range c.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}
