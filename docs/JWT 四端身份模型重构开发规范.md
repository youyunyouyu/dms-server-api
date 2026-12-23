# JWT 四端身份模型重构开发规范

## 一、改造目标

当前 `internal/auth/jwt.go` 使用统一的 `Principal` 结构体承载平台端、商家端、设备端、开放平台四端的身份信息。

这种设计将不同端的字段混合在一起，导致：

1. 各端 Claims 包含大量无关字段。
2. 增加某一端的业务字段会影响公共身份结构。
3. 业务代码需要通过 `Type` 判断当前身份类型。
4. 权限判断逻辑混杂在统一 Principal 中。
5. 不利于四端后续独立演进。

本次改造采用：

**一个 JWT Manager + 一套公共 Claims + 四套独立端 Claims + 四套独立验证入口。**

要求在不改变现有业务认证流程的前提下，完成身份模型解耦。

## 二、总体设计

### 2.1 架构

```text
                  JWT Manager
                       |
              +--------+--------+
              |        |        |
        公共签发/验证逻辑       |
              |                 |
      +-------+-------+---------+--------+
      |       |       |         |        |
   Platform Merchant Device   OpenAPI
    Claims  Claims  Claims    Claims
      |       |       |         |
   平台端    商家端   设备端    开放平台
   中间件    中间件   中间件    中间件
```

设计原则：

- JWT 底层签名、解析、验证逻辑统一复用。
- 四端 Claims 结构完全独立。
- 四端 Audience 严格隔离。
- 不再使用包含所有端字段的统一 Principal。
- 各端 Handler 只获取本端 Claims。
- 不为四端分别创建 JWT Manager。

### 2.2 Audience 常量

保留现有四个 Audience：

```go
const (
    AudiencePlatform = "platform-api"
    AudienceMerchant = "merchant-api"
    AudienceDevice   = "device-api"
    AudienceOpenAPI  = "open-api"
)
```

不同端的 Token 不允许交叉使用。

## 三、Claims 数据结构

### 3.1 公共 Claims

文件：`internal/auth/claims.go`

公共 Claims 只存放 JWT 通用声明：

```go
type BaseClaims struct {
    Subject   string    `json:"sub"`
    Audience  string    `json:"aud"`
    ExpiresAt int64     `json:"exp"`
    IssuedAt  int64     `json:"iat"`
    Issuer    string    `json:"iss,omitempty"`
}
```

字段说明：

| 字段 | JWT Claim | 说明 |
|---|---|---|
| Subject | sub | Token 主体标识 |
| Audience | aud | Token 允许访问的 API 端 |
| ExpiresAt | exp | Unix 秒级过期时间 |
| IssuedAt | iat | Unix 秒级签发时间 |
| Issuer | iss | Token 签发方 |

重要要求：

1. `exp` 必须使用 Unix 秒级数字，符合 JWT NumericDate 标准。
2. `exp` 必须存在且大于零。
3. 验证时必须检查 Token 是否过期。
4. `iss` 必须由 Manager 写入，并在验证时检查。
5. 不允许使用 `time.Time` 直接序列化成 RFC3339 字符串作为 JWT 的 `exp`。
6. Audience 必须严格匹配当前 API 端。

### 3.2 平台端 Claims

文件：`internal/auth/platform.go`

```go
type PlatformClaims struct {
    BaseClaims

    Permissions []string `json:"permissions,omitempty"`
}
```

平台端只包含：

- 用户主体标识（sub）。
- 平台端 Audience。
- 平台端权限列表。
- JWT 公共声明。

提供权限判断方法：

```go
func (c *PlatformClaims) HasPermission(permission string) bool
```

### 3.3 商家端 Claims

文件：`internal/auth/merchant.go`

```go
type MerchantClaims struct {
    BaseClaims

    MerchantID  string   `json:"merchant_id"`
    ShopIDs     []string `json:"shop_ids,omitempty"`
    Permissions []string `json:"permissions,omitempty"`
}
```

商家端只包含：

- 用户主体标识（sub）。
- 商家 ID。
- 有权访问的店铺 ID 列表。
- 商家端权限列表。
- JWT 公共声明。

提供方法：

```go
func (c *MerchantClaims) HasPermission(permission string) bool

func (c *MerchantClaims) HasShop(shopID string) bool
```

注意：

- `MerchantID` 表示当前用户所属商家。
- `ShopIDs` 表示当前 Token 授权访问的店铺范围。
- 不要把商家名称、店铺名称等展示信息放入 Token。

### 3.4 设备端 Claims

文件：`internal/auth/device.go`

```go
type DeviceClaims struct {
    BaseClaims

    MID string `json:"mid"`
}
```

设备端只包含：

- 设备主体标识（sub）。
- 设备 MID。
- 设备端 Audience。
- JWT 公共声明。

设备端不需要：

- Permissions
- Scopes
- MerchantID
- ShopIDs
- KeyID

如果后续设备认证确实需要额外字段，再根据业务需求扩展 DeviceClaims。

### 3.5 开放平台 Claims

文件：`internal/auth/openapi.go`

```go
type OpenAPIClaims struct {
    BaseClaims

    KeyID  string   `json:"key_id"`
    Scopes []string `json:"scopes,omitempty"`
}
```

开放平台只包含：

- 应用主体标识（sub）。
- API Key ID。
- API 授权范围 Scopes。
- 开放平台 Audience。
- JWT 公共声明。

提供方法：

```go
func (c *OpenAPIClaims) HasScope(scope string) bool
```

## 四、JWT Manager 改造

文件：`internal/auth/jwt.go`

### 4.1 Manager 保持统一

```go
type Manager struct {
    secret     []byte
    issuer     string
    accessTTL  time.Duration
    refreshTTL time.Duration
}
```

保留统一 Manager，负责：

- JWT 签发。
- JWT 签名。
- JWT 验证。
- 过期时间管理。
- Issuer 校验。
- Audience 校验。
- Access Token 和 Refresh Token 管理。

不要创建四个独立 Manager。

### 4.2 签发方法

提供以下方法：

```go
func (m *Manager) SignPlatform(
    claims PlatformClaims,
) (string, error)

func (m *Manager) SignMerchant(
    claims MerchantClaims,
) (string, error)

func (m *Manager) SignDevice(
    claims DeviceClaims,
) (string, error)

func (m *Manager) SignOpenAPI(
    claims OpenAPIClaims,
) (string, error)
```

签发规则：

1. Manager 自动填充 Audience。
2. Manager 自动填充 Issuer。
3. Manager 自动填充 IssuedAt。
4. Manager 自动填充 ExpiresAt。
5. 调用方不能通过传入错误 Audience 绕过端隔离。
6. 默认 Access Token TTL 使用现有配置。
7. 保留单次指定 TTL 的能力，尤其是设备认证等特殊场景。

### 4.3 验证方法

提供以下方法：

```go
func (m *Manager) VerifyPlatform(
    token string,
) (*PlatformClaims, error)

func (m *Manager) VerifyMerchant(
    token string,
) (*MerchantClaims, error)

func (m *Manager) VerifyDevice(
    token string,
) (*DeviceClaims, error)

func (m *Manager) VerifyOpenAPI(
    token string,
) (*OpenAPIClaims, error)
```

验证规则：

1. 验证 JWT 格式。
2. 验证签名。
3. 只允许 HS256 算法。
4. 验证 exp 必须存在且有效。
5. 验证 Issuer。
6. 验证 Audience 与当前端一致。
7. 验证主体标识 sub 不为空。
8. 验证当前端特有的必需字段。
9. 验证失败返回明确错误。
10. 不允许将一种端的 Claims 直接转换成另一种端的 Claims。

### 4.4 Refresh Token

保留现有 Access Token / Refresh Token 机制，但明确区分两种 Token 的用途。

要求：

- Refresh Token 不能通过 Access Token 验证入口。
- Refresh Token 使用独立的 Audience 标识，例如 `device-api:refresh`。
- Refresh Token 不应携带不必要的业务权限数据。
- Refresh Token 验证成功后，应恢复原始端 Audience。
- 保留现有 Refresh Token 过期时间配置语义。

特别检查当前代码中 `refreshTTL <= 0` 会自动使用默认 7 天的问题。如果项目需要通过零值禁用 Refresh Token，必须明确实现，不能与默认值逻辑冲突。

## 五、JWT 验证实现要求

### 5.1 exp 处理

当前代码将 `ExpiresAt time.Time` 序列化为 RFC3339 字符串，不符合标准 JWT NumericDate 格式。

统一改为：

```json
{
  "sub": "device-001",
  "aud": "device-api",
  "exp": 1798000000,
  "iat": 1797990000
}
```

其中 exp、iat 均为 Unix 秒级数字。

验证时：

```go
if claims.ExpiresAt <= time.Now().Unix() {
    return ErrTokenExpired
}
```

不允许缺失 exp 的 Token 通过验证。

### 5.2 算法限制

只允许 HS256。

禁止信任 JWT Header 中未经校验的算法声明。

验证时必须确保实际签名算法与预期算法一致。

### 5.3 密钥管理

当前代码存在开发默认密钥：

```go
"dms-server-api-dev-secret-change-me"
```

生产环境不得使用该默认值。

要求：

- 生产环境必须配置 JWT Secret。
- Secret 为空时生产环境启动失败。
- 不允许将生产 Secret 写入代码仓库。
- 保留合理的开发环境配置便利性，但必须有清晰的环境区分。

### 5.4 错误定义

保留现有错误定义，必要时补充：

```go
ErrTokenMalformed
ErrTokenExpired
ErrTokenSignature
ErrAudienceMismatch
ErrIssuerMismatch
ErrInvalidClaims
ErrPrincipalNotFound
```

错误应当便于中间件统一转换为 HTTP 401。

## 六、Gin 中间件改造

四端使用各自独立的认证中间件。

建议目录：

```text
internal/
├── auth/
│   ├── jwt.go
│   ├── claims.go
│   ├── platform.go
│   ├── merchant.go
│   ├── device.go
│   └── openapi.go
│
└── middleware/
    └── auth/
        ├── platform.go
        ├── merchant.go
        ├── device.go
        └── openapi.go
```

### 6.1 平台端中间件

```go
func PlatformAuth(manager *auth.Manager) gin.HandlerFunc
```

执行：

1. 从 Authorization Header 提取 Bearer Token。
2. 调用 `manager.VerifyPlatform(token)`。
3. 验证成功后将 `*auth.PlatformClaims` 写入 Gin Context。
4. 验证失败返回 HTTP 401。

### 6.2 商家端中间件

```go
func MerchantAuth(manager *auth.Manager) gin.HandlerFunc
```

调用：

```go
manager.VerifyMerchant(token)
```

将 `*auth.MerchantClaims` 写入 Context。

### 6.3 设备端中间件

```go
func DeviceAuth(manager *auth.Manager) gin.HandlerFunc
```

调用：

```go
manager.VerifyDevice(token)
```

将 `*auth.DeviceClaims` 写入 Context。

### 6.4 开放平台中间件

```go
func OpenAPIAuth(manager *auth.Manager) gin.HandlerFunc
```

调用：

```go
manager.VerifyOpenAPI(token)
```

将 `*auth.OpenAPIClaims` 写入 Context。

### 6.5 Context 获取方法

提供类型明确的获取方法：

```go
func GetPlatformClaims(c *gin.Context) (*auth.PlatformClaims, bool)

func GetMerchantClaims(c *gin.Context) (*auth.MerchantClaims, bool)

func GetDeviceClaims(c *gin.Context) (*auth.DeviceClaims, bool)

func GetOpenAPIClaims(c *gin.Context) (*auth.OpenAPIClaims, bool)
```

不要让 Handler 再通过 `Type` 字段判断身份类型。

## 七、Handler 使用示例

设备端 Handler：

```go
func (h *Handler) GetDevice(c *gin.Context) {
    claims, ok := middleware.GetDeviceClaims(c)
    if !ok {
        c.JSON(http.StatusUnauthorized, gin.H{
            "message": "unauthorized",
        })
        return
    }

    mid := claims.MID

    // 使用 MID 查询设备业务数据
}
```

商家端 Handler：

```go
func (h *Handler) GetMerchant(c *gin.Context) {
    claims, ok := middleware.GetMerchantClaims(c)
    if !ok {
        c.JSON(http.StatusUnauthorized, gin.H{
            "message": "unauthorized",
        })
        return
    }

    merchantID := claims.MerchantID

    // 根据商家 ID 执行业务逻辑
}
```

平台端 Handler：

```go
func (h *Handler) GetUsers(c *gin.Context) {
    claims, ok := middleware.GetPlatformClaims(c)
    if !ok {
        c.JSON(http.StatusUnauthorized, gin.H{
            "message": "unauthorized",
        })
        return
    }

    if !claims.HasPermission("user:list") {
        c.JSON(http.StatusForbidden, gin.H{
            "message": "forbidden",
        })
        return
    }

    // 查询用户列表
}
```

## 八、项目兼容性与迁移要求

改造前必须先全局检索：

- `auth.Principal`
- `Principal`
- `SignAccess`
- `SignAccessWithTTL`
- `SignRefresh`
- `SignPair`
- `Verify`
- `VerifyRefresh`
- `HasPermission`
- `HasScope`
- `GetPrincipal`
- `Principal` 对应的 Gin Context Key

根据检索结果梳理所有调用位置。

迁移原则：

1. 不允许只修改 JWT 文件而忽略中间件和 Handler。
2. 将平台端 Principal 使用位置迁移到 PlatformClaims。
3. 将商家端 Principal 使用位置迁移到 MerchantClaims。
4. 将设备端 Principal 使用位置迁移到 DeviceClaims。
5. 将开放平台 Principal 使用位置迁移到 OpenAPIClaims。
6. 更新所有 Token 签发位置。
7. 更新所有 Token 验证位置。
8. 更新单元测试和集成测试。
9. 不保留一个包含四端字段的兼容 Principal 作为长期方案。
10. 如果旧 Token 需要过渡兼容，必须明确兼容期限及下线方式，不能无限期接受旧格式。

## 九、单元测试要求

必须覆盖以下场景：

### 9.1 四端正常验证

- 平台端 Token 可以通过平台端验证。
- 商家端 Token 可以通过商家端验证。
- 设备端 Token 可以通过设备端验证。
- 开放平台 Token 可以通过开放平台验证。

### 9.2 Audience 隔离

- 平台端 Token 不能通过商家端验证。
- 平台端 Token 不能通过设备端验证。
- 商家端 Token 不能通过平台端验证。
- 设备端 Token 不能通过开放平台验证。
- 开放平台 Token 不能通过设备端验证。

### 9.3 Token 安全验证

- 错误签名拒绝。
- 过期 Token 拒绝。
- 缺失 exp 拒绝。
- exp 为零或负数拒绝。
- Issuer 不匹配拒绝。
- sub 为空拒绝。
- 错误签名算法拒绝。
- 错误 Claims 必需字段拒绝。
- Refresh Token 不能通过 Access Token 验证。
- Access Token 不能通过 Refresh Token 验证。

### 9.4 权限验证

- 平台端 HasPermission 正确。
- 商家端 HasPermission 正确。
- 商家端 HasShop 正确。
- 开放平台 HasScope 正确。

## 十、完成标准

改造完成后必须满足：

- [ ] 不再使用混合四端字段的 Principal。
- [ ] 存在独立 BaseClaims。
- [ ] 存在四端独立 Claims。
- [ ] 一个 Manager 统一负责 JWT 签发和验证。
- [ ] 四端拥有独立签发入口。
- [ ] 四端拥有独立验证入口。
- [ ] 四端拥有独立 Gin 认证中间件。
- [ ] Handler 通过明确类型的 Claims 获取身份。
- [ ] JWT exp 使用 Unix 秒级数字。
- [ ] 强制验证 exp、iss、aud、sub。
- [ ] Refresh Token 与 Access Token 严格区分。
- [ ] 所有原有调用位置完成迁移。
- [ ] 所有相关测试通过。
- [ ] `go test ./...` 通过。
- [ ] `go vet ./...` 通过。

## 十一、实施要求

请先分析现有项目代码，不要直接按照文档创建一套与项目现有架构冲突的新结构。

实施步骤：

1. 阅读当前 `internal/auth/jwt.go`。
2. 全局检索 Principal 和 JWT Manager 的所有使用位置。
3. 输出当前调用关系和迁移清单。
4. 按照项目现有依赖注入、目录和命名规范实施改造。
5. 迁移四端中间件和 Handler。
6. 补充测试。
7. 执行完整测试和静态检查。
8. 最后输出改造文件清单、接口变化、兼容性影响及测试结果。

**不要顺手重构无关业务代码，不要擅自修改 API 路由、数据库表结构或业务认证流程。**

本次任务的核心是：将 JWT 身份模型从一个混合 Principal 拆分为四端独立 Claims，同时保留 JWT 底层能力的统一复用。