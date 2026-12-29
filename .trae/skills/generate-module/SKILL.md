---
name: generate-module
description: 根据数据库表结构自动生成 Go 业务模块代码（model/repository/service）并改造为项目规范的 api 接入层（handler/errors/routes）。触发场景：用户说"创建模块"、"生成代码"、"新建业务模块"、"帮我搭一个 xxx 模块"、"根据表生成 CRUD"、"类似于 user 模块的代码"等。
---

# generate-module 技能

根据 MySQL 表结构生成业务模块，并按项目 API 规范落地 HTTP 接入层。

## 触发条件

- "帮我创建一个 product 模块"
- "根据 orders 表生成 CRUD 代码"
- "新建一个 xxx 模块，表名 yyy"

## 适用范围与边界

- 本技能只负责**新建**模块；产出的 api 层代码必须遵守 `.trae/rules/api设计规范.md`。
- **存量模块不强制整改**：仍使用 `pkg/response`、201/created 的已有模块不做一次性迁移，
  只有当前任务确实改动到某个接口时，才顺带把该接口迁移到新规范。
- 禁止以"统一规范"为由，顺手改造本次任务未涉及的老模块。

## 必要输入

| 参数 | 说明 | 示例 |
|------|------|------|
| **模块名** | Go package 名，小写 | `product`、`order` |
| **表名** | MySQL 中的表名 | `products`、`orders` |
| **端** | 归属 API 端：platform / merchant / device / openapi / callback | `platform` |
| **资源段** | URL 资源名（kebab-case、复数），可默认由模块名派生 | `device-activation-codes` |

如果用户未明确提供，必须主动询问，不可跳过。

## 执行步骤

### 第 1 步：确认参数

```
请确认：
  模块名：product
  表名：products
  端：platform
  资源段：/products
确认无误后开始生成？
```

### 第 2 步：运行生成脚本

```bash
python .trae/scripts/generate_module.py --module <模块名> --table <表名>
```

脚本行为：
1. 从 `configs/config.yaml` 读取 `database.dsn`（或环境变量 `APP_DATABASE_DSN`）
2. 连接 MySQL → 查询 `information_schema.COLUMNS`
3. 连接或表不存在 → 报错退出，不生成文件
4. 生成 `modules/<模块名>/` 下的 model / repository / service / handler / routes.go

### 第 3 步：按规范改造 HTTP 接入层（必做）

脚本生成的 `modules/<模块名>/handler/` 与 `modules/<模块名>/routes.go` 是旧版结构，
**必须**按 `.trae/rules/api设计规范.md` 改造，参考实现 `api/platform/v1/users`：

1. 删除 `modules/<模块名>/handler/` 与 `modules/<模块名>/routes.go`。
2. 新建 `api/<端>/v1/<资源段>/`，至少包含：
   - `handler.go`：包注释（用途 + URL 前缀 + 设计要点）、`Handler`、`New`、
     Create / Get / List / Update / Delete；方法体固定四步：
     `ctx := ginx.Wrap(c)` → `ctx.DecodeJSON` / `ctx.Pagination` / `ctx.Param`
     → `h.svc.Xxx(ctx.Request.Context(), ...)` → `h.respond(ctx, data, err)`。
   - `errors.go`：`respond` + `mapError`，错误分支统一用 `c.FailWith(http.StatusXxx, err.Error())`，
     未识别错误用 `c.Fail(err)`。
   - `routes.go`：`RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB)`，
     创建 `parent.Group("/<资源段>")`，用方法值注册（`g.GET("/:id", h.Get)`）。
   - `handler_test.go`：nil 依赖触发 503 的白盒测试。
3. Swagger 注释：`@Success` 一律 200，响应类型写 `ginx.Response{data=model.Xxx}`，
   `@Router` 写完整路径。
4. 禁止在 handler 中出现 `c.JSON(...)`、`response.OK/Error/Fail`、手写分页解析。

### 第 4 步：注册路由

在 `api/<端>/v1/routes.go` 添加一行：

```go
<资源包>.RegisterRoutes(protected, gormDB)
```

### 第 5 步：验证

1. `go build ./...`
2. `go vet ./modules/<模块名>/... ./api/<端>/v1/<资源段>/...`
3. `go test ./api/<端>/v1/<资源段>/...`
4. 确认新目录名等于 URL 资源段，且 `go run ./cmd/api-index` 能解析到 Handler。

## 输出结构

```
modules/<模块名>/
├── model/<模块名>.go          # GORM Model + CreateRequest + UpdateRequest + ListResponse DTO
├── repository/repository.go   # 数据访问层
└── service/service.go         # 业务逻辑 + 哨兵错误 + 参数校验

api/<端>/v1/<资源段>/
├── handler.go                 # 对 users 模板的 HTTP 方法
├── errors.go                  # respond + mapError
├── routes.go                  # RegisterRoutes(parent, db)
└── handler_test.go            # 白盒测试
```

## 架构规范

HTTP 层规范以 `.trae/rules/api设计规范.md` 为唯一来源，本技能只补充生成环节的注意点：

1. **依赖方向**：handler → service → repository → db.DB，禁止反向依赖。
2. **无全局单例**：每层通过构造函数注入下层依赖。
3. **Service 层不持有 `*gin.Context`**：参数为 `context.Context` + 普通 struct，返回哨兵错误。
4. **Handler 只做协议转换**：解析参数、调 Service、映射状态码，不写业务判断。
5. **响应统一走 ginx**：成功 200 + `success`，失败 `code` + `message`，创建不再返回 201。

## 已知差异（shortcut）

`shortcut: 生成脚本仍输出旧版 modules/<模块>/handler 与 routes.go（201/created + response.*），生成后必须按第 3 步手工改造，待脚本重写为直接产出 api 层代码时移除该步骤。`

## 类型映射规则

| MySQL 类型 | Go 类型 |
|-----------|---------|
| INT, BIGINT (主键) | uint / uint64 |
| TINYINT(1) | bool |
| VARCHAR, TEXT, CHAR | string |
| DATETIME, TIMESTAMP, DATE | time.Time |
| DECIMAL, FLOAT, DOUBLE | float64 |
| TINYINT, SMALLINT | int8 / int16 |
| BLOB, BINARY | []byte |

## 边界处理

- **`created_at` / `updated_at` / `deleted_at`**：GORM 自动处理，生成时识别为时间戳字段
- **唯一字段检测**：自动识别 `COLUMN_KEY=UNI` 的字段，生成 `FindByXXX` 和 Service 层唯一性检查
- **DB disabled 模式**：`db` 为 nil 时，Service 返回 `ErrServiceUnavailable`，Handler 映射为 503
- **表不存在**：脚本直接报错退出，不生成任何文件

## 故障排查

| 错误信息 | 原因 | 解决 |
|---------|------|------|
| `ModuleNotFoundError: No module named 'pymysql'` | 缺少依赖 | `python -m pip install pymysql pyyaml` |
| `数据库连接失败: Access denied` | DSN 用户名/密码错误 | 检查 config.yaml 中的 database.dsn |
| `数据库连接失败: Can't connect` | MySQL 未启动或端口不通 | 确认 MySQL 服务运行中，防火墙放行 |
| `表 'xxx' 不存在或无字段` | 表名写错或库不对 | 检查表名大小写和 database 名 |
| `无法获取数据库 DSN` | config 文件不存在且无环境变量 | 创建 config.yaml 或设置 `APP_DATABASE_DSN` |

## 示例对话

```
用户：帮我创建一个 product 模块，表名 products
AI：请确认：模块名 product，表名 products，端 platform，资源段 /products？
用户：确认
AI：python .trae/scripts/generate_module.py --module product --table products
    → 连接 MySQL 成功
    → 表 'products' 共 8 个字段
    → modules/product/ 生成完成
    → 按规范改造：删除 modules/product/handler 与 routes.go，
      新建 api/platform/v1/products/{handler.go,errors.go,routes.go,handler_test.go}
    → 在 api/platform/v1/routes.go 注册 products.RegisterRoutes(protected, gormDB)
    → go build / go vet / go test 通过
```
