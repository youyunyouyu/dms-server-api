// Package service 封装设备身份模块的业务逻辑。
//
// 分层约束（与项目其他模块一致）：
//   - Service 不接收 *gin.Context，只接收 context.Context + 普通 struct。
//   - 通过构造函数注入 Repository / Redis ChallengeStore / JWT Manager / Logger。
//   - 返回值使用本包哨兵错误，Handler 用 errors.Is 映射 HTTP 状态码。
package service

import "errors"

// 本包哨兵错误，供 Handler 层用 errors.Is 映射 HTTP 状态码。
var (
	// ErrServiceUnavailable 依赖（DB / JWT）未初始化 → 503。
	ErrServiceUnavailable = errors.New("device identity service is unavailable")

	// ErrChallengeStoreUnavailable Redis 未启用或不可达 → 503（fail-closed）。
	ErrChallengeStoreUnavailable = errors.New("device authentication is temporarily unavailable")

	// ErrInvalidPaginationPage page <= 0 → 400。
	ErrInvalidPaginationPage = errors.New("page must be positive")

	// ErrInvalidPaginationSize size 非法 → 400。
	ErrInvalidPaginationSize = errors.New("size must be positive and <= 100")

	// ErrInvalidPublicKey 公钥不是合法 Base64 或长度不是 32 字节 → 400。
	ErrInvalidPublicKey = errors.New("invalid ed25519 public key")

	// ErrInvalidPrivateKey 私钥不是合法 Base64 或长度不是 64 字节 → 400。
	ErrInvalidPrivateKey = errors.New("invalid ed25519 private key")

	// ErrActivationCodeInvalid 激活码不存在 / 已使用 / 已撤销 / 已过期 / 类型无效 → 400。
	// 统一文案，避免泄露激活码归属信息。
	ErrActivationCodeInvalid = errors.New("activation code is invalid or unavailable")

	// ErrPreboundDeviceUnavailable 预绑定设备不存在 / 类型不匹配 / 已有有效凭证 → 400。
	ErrPreboundDeviceUnavailable = errors.New("prebound device is not available for enrollment")

	// ErrMIDSequenceExhausted 全局 MID 序号达到上限 → 409。
	ErrMIDSequenceExhausted = errors.New("mid sequence exhausted")

	// ErrDeviceTypeNotFound 激活码/请求引用的设备类型未登记 → 400。
	ErrDeviceTypeNotFound = errors.New("device type not found")

	// ErrInvalidQuantity 生成数量非法 → 400。
	ErrInvalidQuantity = errors.New("quantity must be positive and <= 500")

	// ErrInvalidExpiresAt 有效期格式非法或已过期 → 400。
	ErrInvalidExpiresAt = errors.New("expires_at must be a valid future datetime")

	// ErrActivationCodeNotFound 激活码不存在 → 404。
	ErrActivationCodeNotFound = errors.New("activation code not found")

	// ErrActivationCodeNotRevocable 激活码已使用，不可撤销 → 409。
	ErrActivationCodeNotRevocable = errors.New("activation code is not revocable")

	// ErrCredentialNotFound 设备凭证不存在或不属于该设备 → 404。
	ErrCredentialNotFound = errors.New("device credential not found")

	// ErrDeviceNotFound 设备不存在 → 404。
	ErrDeviceNotFound = errors.New("device not found")

	// ErrAuthFailed 设备认证失败（统一文案，不区分具体原因）→ 401。
	ErrAuthFailed = errors.New("device authentication failed")
)
