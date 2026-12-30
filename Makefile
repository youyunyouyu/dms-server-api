# ============================================================================
# dms-server-api Makefile (Windows 版)
#
# 前置条件（二选一）：
#   1. 安装 Git for Windows（自带 Git Bash，内含 GNU make）
#      下载地址：https://git-scm.com/download/win
#      在 Git Bash 终端中使用本文件：make -f Makefile.win build
#
#   2. 通过 Chocolatey 安装 make：
#      choco install make
#      在 PowerShell 或 cmd 中使用：make -f Makefile.win build
#
# 用法：
#   make -f Makefile.win build          本地构建（输出 .exe）
#   make -f Makefile.win test           运行单元测试
#   make -f Makefile.win vet            go vet
#   make -f Makefile.win lint           golangci-lint run
#   make -f Makefile.win vulncheck      govulncheck ./...
#   make -f Makefile.win swagger        生成完整 swagger.json + 拆分 4 份子文档
#   make -f Makefile.win swagger-all    同上（等价别名）
#   make -f Makefile.win swagger-platform   只生成 Platform API 文档
#   make -f Makefile.win swagger-merchant   只生成 Merchant API 文档
#   make -f Makefile.win swagger-device     只生成 Device API 文档
#   make -f Makefile.win swagger-openapi    只生成 Open API 文档
#   make -f Makefile.win api-index      重新生成接口索引 docs/api/endpoint-index.md
#   make -f Makefile.win api-check      路由归属检查 + Operation ID 唯一性 + 索引一致性（CI 使用）
#   make -f Makefile.win api-index-check  api-check 的等价别名
#   make -f Makefile.win docker-build   构建 Docker 镜像
#   make -f Makefile.win docker-up      docker compose up -d
#   make -f Makefile.win docker-down    docker compose down
#   make -f Makefile.win clean          清理构建产物
#   make -f Makefile.win version        查看版本号
# ============================================================================

BINARY_NAME   := dms-server-api.exe
BUILD_VERSION := $(shell git describe --tags --always --dirty 2>nul || echo dev)
BUILD_COMMIT  := $(shell git rev-parse --short HEAD 2>nul || echo none)
BUILD_TIME    := $(shell powershell -NoProfile -Command "[DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')")
BUILD_DIR     := bin

# 版本信息注入 cmd/service 包（package main，符号前缀必须是 main.）
LDFLAGS       := -s -w -X 'main.Version=$(BUILD_VERSION)' -X 'main.Commit=$(BUILD_COMMIT)' -X 'main.BuildTime=$(BUILD_TIME)'

.PHONY: all build test vet lint vulncheck swagger swagger-all swagger-platform swagger-merchant swagger-device swagger-openapi api-index api-check api-index-check docker-build docker-up docker-down docker-logs clean version

all: vet test build

# ---- Go ----

build:
	@if not exist $(BUILD_DIR) mkdir $(BUILD_DIR)
	set CGO_ENABLED=0 && go build -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/service

start:
	$(BUILD_DIR)\$(BINARY_NAME) serve --config="configs/config.yaml"

worker:
	$(BUILD_DIR)\$(BINARY_NAME) worker --config="configs/config.yaml"

migrate:
	$(BUILD_DIR)\$(BINARY_NAME) migrate up --config="configs/config.yaml"	

proxy:
	@set HTTPS_PROXY=http://127.0.0.1:9888&& $(BUILD_DIR)\$(BINARY_NAME) serve --config="configs/config.yaml"

test:
	go test ./... -count=1

vet:
	go vet ./...

lint:
	golangci-lint run

vulncheck:
	govulncheck ./...

device-token:
	go test ./internal/auth -run TestGenerateDeviceToken -v -mid SJK609001 -sub SJK609001 -ttl 2400h	

# ---- Swagger ----

# 统一入口：先生成完整 swagger.json，再拆分 4 份子文档到 docs/swagger/<name>/swagger.json
#浏览器访问 文档 `http://localhost:8080/docs` 完整总览
#`http://localhost:8080/docs-split/platform` Platform 
#`http://localhost:8080/docs-split/merchant` Merchant
#`http://localhost:8080/docs-split/device` Device 
#`http://localhost:8080/docs-split/openapi` Open
SWAGGER_ROOT := docs/swagger

swagger-all:
	@swag init --generalInfo cmd/service/main.go --output $(SWAGGER_ROOT) --parseDependency --parseInternal
	@go run cmd/swagger-split/main.go --input $(SWAGGER_ROOT)/swagger.json --output $(SWAGGER_ROOT)

swagger: swagger-all

swagger-platform:
	@swag init --generalInfo cmd/service/main.go --output $(SWAGGER_ROOT) --parseDependency --parseInternal
	@go run cmd/swagger-split/main.go --input $(SWAGGER_ROOT)/swagger.json --output $(SWAGGER_ROOT) --only platform

swagger-merchant:
	@swag init --generalInfo cmd/service/main.go --output $(SWAGGER_ROOT) --parseDependency --parseInternal
	@go run cmd/swagger-split/main.go --input $(SWAGGER_ROOT)/swagger.json --output $(SWAGGER_ROOT) --only merchant

swagger-device:
	@swag init --generalInfo cmd/service/main.go --output $(SWAGGER_ROOT) --parseDependency --parseInternal
	@go run cmd/swagger-split/main.go --input $(SWAGGER_ROOT)/swagger.json --output $(SWAGGER_ROOT) --only device

swagger-openapi:
	@swag init --generalInfo cmd/service/main.go --output $(SWAGGER_ROOT) --parseDependency --parseInternal
	@go run cmd/swagger-split/main.go --input $(SWAGGER_ROOT)/swagger.json --output $(SWAGGER_ROOT) --only openapi


version:
	@echo version: $(BUILD_VERSION)

# ---- API 检查 ----
# 事实来源是 api/**/routes.go 的 Gin 路由注册代码：工具在进程内执行真实注册，
# 读取 gin.Engine.Routes() 并用 Go AST 定位 Handler 文件与方法。
API_INDEX := docs/api/endpoint-index.md

api-index:
	@go run ./cmd/api-index -out $(API_INDEX)

# 完整检查：路由完整性 + URL/目录归属 + Handler 文件定位 + 跨模块注册
#          + Operation ID 唯一性 + 接口索引一致性
api-check:
	@go run ./cmd/api-index -check -out $(API_INDEX)

api-index-check: api-check

# ---- Docker ----

DOCKER_IMAGE  := dms-server-api:latest

docker-build:
	docker build ^
		--build-arg BUILD_VERSION=$(BUILD_VERSION) ^
		--build-arg BUILD_COMMIT=$(BUILD_COMMIT) ^
		--build-arg BUILD_TIME=$(BUILD_TIME) ^
		-t $(DOCKER_IMAGE) ^
		.

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f app

# ---- 清理 ----

clean:
	if exist $(BUILD_DIR) rmdir /s /q $(BUILD_DIR)
	if exist $(BINARY_NAME) del /q $(BINARY_NAME)


