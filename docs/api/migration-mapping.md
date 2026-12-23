# API 目录迁移映射表（URL → 目录严格对应）

本次整改只调整**代码目录与路由注册结构**，不修改任何 URL、HTTP Method、请求/响应结构与业务逻辑。

- 规范：`api/{端}/{版本}/{URL业务资源}/`，每个业务目录必须同时拥有 `routes.go` 与 `handler.go`。
- 旧目录名如 `deviceauth` / `deviceidentity` / `devicecomm` 已全部废除。
- 索引与归属校验：见 [endpoint-index.md](./endpoint-index.md)，执行 `make api-check`。

## 1. Device（`/api/device/v1`）

| Method | URL | 旧目录（文件） | 新目录 |
| --- | --- | --- | --- |
| POST | `/api/device/v1/enroll` | `api/device/v1/deviceidentity`（enrollment.go） | `api/device/v1/enroll` |
| POST | `/api/device/v1/keypair` | `api/device/v1/deviceidentity`（keypair.go） | `api/device/v1/keypair` |
| POST | `/api/device/v1/auth/challenge` | `api/device/v1/deviceidentity`（auth.go） | `api/device/v1/auth` |
| POST | `/api/device/v1/auth/verify` | `api/device/v1/deviceidentity`（auth.go） | `api/device/v1/auth` |
| POST | `/api/device/v1/auth/sign` | `api/device/v1/deviceidentity`（keypair.go） | `api/device/v1/auth` |
| POST | `/api/device/v1/auth/login` | `api/device/v1/deviceauth` | `api/device/v1/auth` |
| POST | `/api/device/v1/auth/refresh` | `api/device/v1/deviceauth` | `api/device/v1/auth` |
| POST | `/api/device/v1/auth/logout` | `api/device/v1/deviceauth` | `api/device/v1/auth` |
| POST | `/api/device/v1/heartbeat` | `api/device/v1/devicecomm` | `api/device/v1/heartbeat` |
| GET | `/api/device/v1/config` | `api/device/v1/devicecomm` | `api/device/v1/config` |
| POST | `/api/device/v1/config/ack` | `api/device/v1/devicecomm` | `api/device/v1/config` |
| POST | `/api/device/v1/status` | `api/device/v1/devicecomm` | `api/device/v1/status` |
| POST | `/api/device/v1/events` | `api/device/v1/devicecomm` | `api/device/v1/events` |
| POST | `/api/device/v1/logs` | `api/device/v1/devicecomm` | `api/device/v1/logs` |

说明：`deviceidentity` 的 5 个接口按各自 URL 首段拆分；`deviceauth` 的 login/refresh/logout
与 challenge/verify/sign 同属 URL 资源 `auth`，因此合并到同一个 `auth` 模块（Handler 方法名不变）。

## 2. Platform（`/api/platform/v1`）

| Method | URL | 旧目录（文件） | 新目录 |
| --- | --- | --- | --- |
| POST/GET | `/api/platform/v1/users`、`/users/:id` | `api/platform/v1/user` | `api/platform/v1/users` |
| POST/GET/PUT/DELETE | `/api/platform/v1/devices`、`/devices/:id` | `api/platform/v1/device` | `api/platform/v1/devices` |
| GET | `/api/platform/v1/devices/:id/credentials` | `api/platform/v1/deviceidentity`（credential.go） | `api/platform/v1/devices`（credential.go） |
| POST | `/api/platform/v1/devices/:id/credentials/:key_id/revoke` | 同上 | 同上 |
| GET | `/api/platform/v1/devices/:id/fingerprints` | 同上 | 同上 |
| POST | `/api/platform/v1/devices/:id/disable` | 同上 | 同上 |
| POST | `/api/platform/v1/devices/:id/enable` | 同上 | 同上 |
| POST/GET | `/api/platform/v1/device-activation-codes`、`/:id` | `api/platform/v1/deviceidentity`（activation_code.go） | `api/platform/v1/device-activation-codes` |
| POST | `/api/platform/v1/device-activation-codes/:id/revoke` | 同上 | 同上 |
| GET | `/api/platform/v1/system/info` | `api/platform/v1/system` | 不变 |
| POST/GET | `/api/platform/v1/auth/login`、`/refresh`、`/logout`、`/me` | `api/platform/v1/identity` | `api/platform/v1/auth`（**当前未挂载**） |

说明：`/devices` 的子资源（credentials / fingerprints / disable / enable）与设备 CRUD 同属 URL 首段
`devices`，因此放在同一目录，用 `handler.go` / `credential.go` 保留业务边界。

## 3. Merchant（`/api/merchant/v1`）

| Method | URL | 旧目录 | 新目录 |
| --- | --- | --- | --- |
| POST/GET | `/api/merchant/v1/auth/login`、`/refresh`、`/logout`、`/me` | `api/merchant/v1/identity` | `api/merchant/v1/auth` |
| GET/PUT | `/api/merchant/v1/profile` | `api/merchant/v1/merchant` | `api/merchant/v1/profile` |
| GET/POST/PUT/DELETE | `/api/merchant/v1/members`、`/members/:id` | `api/merchant/v1/merchant` | `api/merchant/v1/members` |
| POST/GET/PUT/DELETE | `/api/merchant/v1/shops`、`/shops/:id` | `api/merchant/v1/shop` | `api/merchant/v1/shops` |

## 4. OpenAPI

| Method | URL | 旧目录 | 新目录 |
| --- | --- | --- | --- |
| POST | `/open/oauth/token` | `api/openapi/v1/openauth` | `api/openapi/v1/oauth` |
| GET/POST | `/open/v1/devices`、`/:id`、`/:id/status`、`/:id/commands` | `api/openapi/v1/device` | `api/openapi/v1/devices` |
| GET | `/open/v1/orders`、`/:id` | `api/openapi/v1/order` | `api/openapi/v1/orders` |

## 5. 其他调整

| 项目 | 调整 |
| --- | --- |
| `api/*/v1/{handler,middleware,request,response}` | 已删除（空目录，不属于 URL 业务资源） |
| `api/device/v1/internal/httpx` | 新增：设备端 Handler 共享辅助（device Principal、错误映射），不对应 URL，无 routes.go |
| `cmd/api-index` | 新增 AST 路由归属检查与 6 列索引（Method / URL / Route File / Handler File / Handler Method / Operation ID） |
| `make api-check` | 新增：路由完整性 + URL/目录归属 + Handler 文件定位 + Operation ID 唯一性 + 索引一致性 |
