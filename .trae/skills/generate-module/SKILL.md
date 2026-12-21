---
name: generate-module
description: 根据数据库表结构自动生成 Go 业务模块代码（model/repository/service/handler/routes.go）。触发场景：用户说"创建模块"、"生成代码"、"新建业务模块"、"帮我搭一个 xxx 模块"、"根据表生成 CRUD"、"类似于 user 模块的代码"等。
---

# generate-module 技能

根据 MySQL 数据库表结构，自动生成符合本项目架构规范的 Go 业务模块。

## 触发条件

当用户请求创建新的业务模块时，例如：
- "帮我创建一个 product 模块"
- "根据 orders 表生成 CRUD 代码"
- "新建一个 xxx 模块，表名 yyy"

## 必要输入

执行前必须确认以下两个参数：

| 参数 | 说明 | 示例 |
|------|------|------|
| **模块名** | Go package 名，小写 | `product`, `order`, `inventory` |
| **表名** | MySQL 中的表名 | `products`, `orders`, `inventory` |

如果用户未明确提供，必须主动询问，不可跳过。

## 执行步骤

### 第 1 步：确认参数

向用户确认模块名和表名：

```
请确认：
  模块名：product
  表名：products
确认无误后开始生成？
```

### 第 2 步：运行生成脚本

```bash
python .trae/scripts/generate_module.py --module <模块名> --table <表名>
```

**脚本会自动**：
1. 从 `configs/config.yaml` 读取 `database.dsn`（或环境变量 `APP_DATABASE_DSN`）
2. 连接 MySQL → 查询 `information_schema.COLUMNS` 获取表结构
3. 如果连接失败 → 报错退出并提示原因（DSN 错误、表不存在、网络不通等）
4. 如果连接成功 → 生成 5 个文件到 `modules/<模块名>/`

**如果用户手动提供了 DSN**（config 文件不可用时）：
```bash
python .trae/scripts/generate_module.py --module <模块名> --table <表名> --dsn "root:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4"
```

### 第 3 步：检查生成结果

脚本完成后，必须：
1. 读取生成的文件，确认内容正确（字段类型、GORM tag、DTO 结构）
2. 如果 Go 项目能编译，运行 `go vet ./modules/<模块名>/...` 验证语法
3. 向用户展示生成的文件列表和关键字段映射

### 第 4 步：提示后续步骤

告知用户需要手动完成的工作：
- 在路由注册处添加 `<模块名>.RegisterRoutes(router, db.DB)`
- 如果有唯一约束字段，在 service 层已自动加入唯一性检查
- 根据业务需要补充额外的校验逻辑

## 输出结构

```
modules/<模块名>/
├── model/<模块名>.go          # GORM Model + CreateRequest + UpdateRequest + ListResponse DTO
├── repository/repository.go   # GORM 数据访问层（Create/FindByID/FindByXXX/FindPage/Update/Delete）
├── service/service.go         # 业务逻辑 + 哨兵错误 + 参数校验
├── handler/handler.go         # HTTP Handler + mapError
└── routes.go                  # RegisterRoutes 函数
```

## 架构规范（必须遵守）

生成代码严格遵循以下项目架构原则：

1. **依赖方向**：handler → service → repository → db.DB
2. **无全局单例**：每层通过构造函数注入下层依赖
3. **Handler 层**：可使用 `*gin.Context`，负责参数解析和 HTTP 状态码映射
4. **Service 层**：**不持有** `*gin.Context`，参数为 `context.Context` + 普通 struct，返回哨兵错误
5. **Repository 层**：通过构造函数接收 `*gorm.DB`，返回 error（不做 HTTP 映射）
6. **错误处理**：Handler 用 `errors.Is()` 判断 Service 层的哨兵错误，映射为 HTTP 状态码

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

- **`created_at` / `updated_at` / `deleted_at`**：GORM 自动处理，生成时自动识别为时间戳字段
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
AI：请确认：模块名 product，表名 products，确认后开始生成？
用户：确认
AI：python .trae/scripts/generate_module.py --module product --table products
    → 连接 MySQL 成功
    → 表 'products' 共 8 个字段
    → 生成完成 ✓
    请在 cmd/service/main.go 添加: product.RegisterRoutes(router, db.DB)
```
