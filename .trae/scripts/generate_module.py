# -*- coding: utf-8 -*-
"""
根据数据库表结构生成 Go 业务模块代码。

用法：
    python generate_module.py --module user --table users
    python generate_module.py --module user --table users --dsn "root:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4"

依赖：pymysql, pyyaml
"""

import argparse
import os
import re
import sys
from pathlib import Path
from urllib.parse import urlparse, parse_qs

import yaml

try:
    import pymysql
except ImportError:
    print("ERROR: 缺少依赖 pymysql，请先运行: python -m pip install pymysql pyyaml", file=sys.stderr)
    sys.exit(1)


# ============================================================================
# DSN 解析 & 数据库连接
# ============================================================================

def parse_dsn(dsn: str) -> dict:
    """
    解析 MySQL DSN 格式: user:pass@tcp(host:port)/dbname?params

    返回 dict: host, port, user, password, database, charset
    """
    try:
        # pymysql 不接受标准 URL scheme，手动解析
        # 格式: user:pass@tcp(host:port)/dbname?params
        dsn = dsn.strip()
        if "://" in dsn:
            # 去掉可能的 scheme
            dsn = dsn.split("://", 1)[1]

        # 分离 userinfo 和 host 部分
        if "@" not in dsn:
            raise ValueError(f"DSN 缺少 '@' 分隔符: {dsn}")

        userinfo, rest = dsn.split("@", 1)
        if ":" in userinfo:
            user, password = userinfo.split(":", 1)
        else:
            user, password = userinfo, ""

        # 处理 tcp(host:port) 或直接 host:port
        rest = rest.strip()
        if rest.startswith("tcp("):
            # tcp(host:port)/dbname?params
            close_paren = rest.find(")")
            if close_paren == -1:
                raise ValueError(f"DSN tcp() 缺少闭合括号: {dsn}")
            host_part = rest[4:close_paren]
            after_tcp = rest[close_paren + 1:]
        elif "/" in rest:
            # host:port/dbname?params
            host_part, _, after_tcp = rest.partition("/")
        else:
            raise ValueError(f"DSN 无法解析 host 部分: {dsn}")

        if ":" in host_part:
            host, port = host_part.rsplit(":", 1)
            port = int(port)
        else:
            host, port = host_part, 3306

        # 分离数据库名和查询参数
        # after_tcp 可能带前导 "/"（如 tcp(host)/dbname），去掉它
        after_tcp = after_tcp.lstrip("/")
        if "?" in after_tcp:
            dbname, _, query = after_tcp.partition("?")
        else:
            dbname = after_tcp
            query = ""

        # 解析查询参数
        charset = "utf8mb4"
        if query:
            params = parse_qs(query)
            if "charset" in params:
                charset = params["charset"][0]

        if not dbname:
            raise ValueError(f"DSN 缺少数据库名: {dsn}")

        return {
            "host": host,
            "port": port,
            "user": user,
            "password": password,
            "database": dbname,
            "charset": charset,
        }
    except Exception as e:
        raise ValueError(f"解析 DSN 失败: {e}")


def read_dsn_from_config(config_path: str = None) -> str:
    """从 config.yaml 读取 database.dsn"""
    # 尝试路径
    candidates = []
    if config_path:
        candidates.append(config_path)
    candidates += [
        "configs/config.yaml",
        "configs/config.sample.yaml",
        "config.yaml",
    ]

    for path in candidates:
        p = Path(path)
        if p.exists():
            try:
                with open(p, "r", encoding="utf-8") as f:
                    cfg = yaml.safe_load(f)
                dsn = cfg.get("database", {}).get("dsn", "")
                if dsn:
                    return dsn
            except Exception as e:
                print(f"WARN: 读取 {path} 失败: {e}", file=sys.stderr)
                continue

    # 尝试环境变量
    env_dsn = os.environ.get("APP_DATABASE_DSN", "")
    if env_dsn:
        return env_dsn

    return ""


def connect_db(dsn: str):
    """连接 MySQL，失败则报错退出"""
    try:
        params = parse_dsn(dsn)
        print(f"INFO: 连接 MySQL {params['user']}@{params['host']}:{params['port']}/{params['database']} ...")
        conn = pymysql.connect(
            host=params["host"],
            port=params["port"],
            user=params["user"],
            password=params["password"],
            database=params["database"],
            charset=params["charset"],
            cursorclass=pymysql.cursors.DictCursor,
            connect_timeout=5,
        )
        print("INFO: 数据库连接成功")
        return conn
    except pymysql.OperationalError as e:
        print(f"ERROR: 数据库连接失败: {e}", file=sys.stderr)
        sys.exit(1)
    except ValueError as e:
        print(f"ERROR: {e}", file=sys.stderr)
        sys.exit(1)


# ============================================================================
# 表结构查询
# ============================================================================

def get_table_columns(conn, table_name: str, database: str) -> list:
    """查询表字段信息"""
    sql = """
    SELECT
        COLUMN_NAME,
        DATA_TYPE,
        COLUMN_TYPE,
        IS_NULLABLE,
        COLUMN_KEY,
        COLUMN_DEFAULT,
        EXTRA,
        COLUMN_COMMENT,
        CHARACTER_MAXIMUM_LENGTH,
        NUMERIC_PRECISION,
        NUMERIC_SCALE
    FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = %s AND TABLE_NAME = %s
    ORDER BY ORDINAL_POSITION
    """
    try:
        with conn.cursor() as cur:
            cur.execute(sql, (database, table_name))
            rows = cur.fetchall()
        if not rows:
            print(f"ERROR: 表 '{table_name}' 不存在或无字段", file=sys.stderr)
            sys.exit(1)
        return rows
    except pymysql.ProgrammingError as e:
        print(f"ERROR: 查询表结构失败: {e}", file=sys.stderr)
        sys.exit(1)


# ============================================================================
# 类型映射
# ============================================================================

def mysql_to_go_type(col: dict) -> str:
    """MySQL 类型 → Go 类型"""
    data_type = col["DATA_TYPE"].lower()
    col_type = col["COLUMN_TYPE"].lower()
    nullable = col["IS_NULLABLE"] == "YES"

    # 特殊检测 tinyint(1) 作为 bool
    if data_type == "tinyint" and "tinyint(1)" in col_type:
        return "bool"

    type_map = {
        # 整数
        "tinyint": "int8",
        "smallint": "int16",
        "mediumint": "int32",
        "int": "int",
        "integer": "int",
        "bigint": "int64",
        # 无符号
        "unsigned": None,  # 下面单独处理
        # 浮点
        "float": "float32",
        "double": "float64",
        "decimal": "float64",
        # 字符串
        "char": "string",
        "varchar": "string",
        "text": "string",
        "mediumtext": "string",
        "longtext": "string",
        "tinytext": "string",
        "enum": "string",
        "set": "string",
        "json": "string",
        # 时间
        "date": "time.Time",
        "datetime": "time.Time",
        "timestamp": "time.Time",
        "year": "int",
        "time": "string",
        # 二进制
        "binary": "[]byte",
        "varbinary": "[]byte",
        "blob": "[]byte",
        "mediumblob": "[]byte",
        "longblob": "[]byte",
    }

    go_type = type_map.get(data_type, "string")

    # 主键 int 类型用 uint（GORM 惯例）
    if col["COLUMN_KEY"] == "PRI" and data_type in ("int", "bigint", "integer"):
        # 检查是否 unsigned
        if "unsigned" in col_type:
            go_type = "uint64" if data_type == "bigint" else "uint"
        else:
            go_type = "uint64" if data_type == "bigint" else "uint"

    return go_type


def go_zero_value(go_type: str) -> str:
    """Go 类型的零值"""
    zero_map = {
        "string": '""',
        "bool": "false",
        "int": "0",
        "int8": "0",
        "int16": "0",
        "int32": "0",
        "int64": "0",
        "uint": "0",
        "uint8": "0",
        "uint16": "0",
        "uint32": "0",
        "uint64": "0",
        "float32": "0",
        "float64": "0",
        "time.Time": "time.Time{}",
        "[]byte": "nil",
    }
    return zero_map.get(go_type, "nil")


def to_snake_case(name: str) -> str:
    """PascalCase → snake_case"""
    s1 = re.sub(r"(.)([A-Z][a-z]+)", r"\1_\2", name)
    return re.sub(r"([a-z0-9])([A-Z])", r"\1_\2", s1).lower()


# Go 常见缩写映射：保持全大写
_GO_ACRONYMS = {
    "id", "url", "uri", "mac", "ip", "http", "https", "api", "json", "xml",
    "sql", "db", "dsn", "tls", "ssl", "os", "cpu", "gpu", "uuid", "uid",
    "pid", "tcp", "udp", "rpc", "jwt", "csrf", "cors", "seo", "ui", "ux",
    "html", "css", "js", "ts", "yml", "yaml", "csv", "pdf",
}


def to_pascal_case(name: str) -> str:
    """snake_case → PascalCase，处理 Go 缩写（id→ID, url→URL, mac→MAC ...）"""
    parts = re.split(r"_|\s", name)
    result = []
    for p in parts:
        if not p:
            continue
        lower = p.lower()
        if lower in _GO_ACRONYMS:
            result.append(lower.upper())
        else:
            result.append(p.capitalize())
    return "".join(result)


def to_camel_case(name: str) -> str:
    """snake_case → camelCase"""
    pascal = to_pascal_case(name)
    return pascal[0].lower() + pascal[1:] if pascal else pascal


def pluralize(name: str) -> str:
    """简单复数化"""
    if name.endswith("y") and len(name) > 1 and name[-2] not in "aeiou":
        return name[:-1] + "ies"
    if name.endswith(("s", "x", "z", "ch", "sh")):
        return name + "es"
    return name + "s"


# ============================================================================
# GORM tag 生成
# ============================================================================

def build_gorm_tag(col: dict, go_type: str) -> str:
    """构建 GORM struct tag"""
    parts = []
    col_name = col["COLUMN_NAME"]

    if col["COLUMN_KEY"] == "PRI":
        parts.append("primarykey")
    parts.append(f"column:{col_name}")

    if col["IS_NULLABLE"] == "NO" and col["COLUMN_KEY"] != "PRI":
        parts.append("not null")

    # 字符串长度
    if go_type == "string":
        if col.get("CHARACTER_MAXIMUM_LENGTH"):
            parts.append(f"size:{col['CHARACTER_MAXIMUM_LENGTH']}")

    # auto_increment
    if col.get("EXTRA") and "auto_increment" in str(col["EXTRA"]).lower():
        parts.append("autoIncrement")

    return ";".join(parts)


def build_json_tag(col: dict) -> str:
    """构建 JSON struct tag"""
    return col["COLUMN_NAME"]


# ============================================================================
# 模板生成
# ============================================================================

def _is_gorm_auto_timestamp(col: dict) -> bool:
    """判断是否为 GORM 自动处理的时间戳字段。
    只有名称是 created_at/updated_at/deleted_at 且类型为 datetime/timestamp/date 时才算。
    若 deleted_at 是 bigint（时间戳），则不作为 GORM 自动字段。
    """
    col_name = col["COLUMN_NAME"].lower()
    if col_name not in ("created_at", "updated_at", "deleted_at"):
        return False
    data_type = col["DATA_TYPE"].lower()
    return data_type in ("datetime", "timestamp", "date")


def generate_model(module_name: str, entity_name: str, table_name: str, columns: list, go_pkg: str) -> str:
    """生成 model/<module>.go"""
    # 过滤掉 GORM 自动时间戳字段（仅 datetime/timestamp/date 类型）
    real_cols = [c for c in columns if not _is_gorm_auto_timestamp(c)]

    lines = []
    lines.append(f"// Package model 定义 {module_name} 模块的 GORM Model 和 DTO。")
    lines.append("//")
    lines.append("// 设计要点：")
    lines.append("//   - Model 层只负责数据结构定义，不包含业务逻辑。")
    lines.append("//   - CreateRequest / UpdateRequest 定义在本包（DTO 与 Model 同包，")
    lines.append("//     Handler 构造 body 绑定）。")
    lines.append("package model")
    lines.append("")
    lines.append("import \"time\"")
    lines.append("")
    lines.append(f"// {entity_name} 是 GORM 对应的 {table_name} 表。")
    lines.append(f"type {entity_name} struct {{")

    for col in columns:
        col_name = col["COLUMN_NAME"]
        go_type = mysql_to_go_type(col)
        gorm_tag = build_gorm_tag(col, go_type)
        json_tag = build_json_tag(col)

        field_name = to_pascal_case(col_name)
        if _is_gorm_auto_timestamp(col):
            # GORM 自动时间戳字段
            lines.append(f"\t{field_name} time.Time `gorm:\"column:{col_name}\" json:\"{json_tag}\"`")
        else:
            lines.append(f"\t{field_name} {go_type} `gorm:\"{gorm_tag}\" json:\"{json_tag}\"`")

    lines.append("}")
    lines.append("")
    lines.append(f"// TableName 强制表名为 {table_name}。")
    lines.append(f"func ({entity_name}) TableName() string {{ return \"{table_name}\" }}")
    lines.append("")

    # 找出非主键、非时间戳字段用于 DTO
    create_fields = [c for c in real_cols if c["COLUMN_KEY"] != "PRI"]

    # CreateRequest
    lines.append(f"// Create{entity_name}Request 是创建 {entity_name.lower()} 时 Handler 解析的请求体 DTO。")
    lines.append(f"type Create{entity_name}Request struct {{")
    for col in create_fields:
        go_type = mysql_to_go_type(col)
        field_name = to_pascal_case(col["COLUMN_NAME"])
        json_name = build_json_tag(col)
        binding = 'binding:"required"' if col["IS_NULLABLE"] == "NO" else ''
        if binding:
            lines.append(f"\t{field_name} {go_type} `json:\"{json_name}\" {binding}`")
        else:
            lines.append(f"\t{field_name} {go_type} `json:\"{json_name}\"`")
    lines.append("}")
    lines.append("")

    # UpdateRequest（指针类型，支持部分更新）
    lines.append(f"// Update{entity_name}Request 是更新 {entity_name.lower()} 时 Handler 解析的请求体 DTO。")
    lines.append(f"type Update{entity_name}Request struct {{")
    for col in create_fields:
        go_type = mysql_to_go_type(col)
        field_name = to_pascal_case(col["COLUMN_NAME"])
        json_name = build_json_tag(col)
        lines.append(f"\t{field_name} *{go_type} `json:\"{json_name},omitempty\"`")
    lines.append("}")
    lines.append("")

    # ListResponse
    lines.append(f"// List{entity_name}Response 是分页列表的返回 DTO。")
    lines.append(f"type List{entity_name}Response struct {{")
    lines.append(f"\tItems []{entity_name} `json:\"items\"`")
    lines.append(f"\tTotal int64 `json:\"total\"`")
    lines.append(f"\tPage int `json:\"page\"`")
    lines.append(f"\tSize int `json:\"size\"`")
    lines.append("}")

    return "\n".join(lines) + "\n"


def generate_repository(module_name: str, entity_name: str, table_name: str, columns: list, go_pkg: str) -> str:
    """生成 repository/repository.go"""
    gorm_auto_cols = {"created_at", "updated_at", "deleted_at"}
    real_cols = [c for c in columns if c["COLUMN_NAME"] not in gorm_auto_cols]
    pk_col = next((c for c in real_cols if c["COLUMN_KEY"] == "PRI"), None)
    pk_go_type = mysql_to_go_type(pk_col) if pk_col else "uint"

    # 找一个唯一字段用于 FindByXXX（除了主键）
    unique_cols = [c for c in real_cols if c["COLUMN_KEY"] == "UNI"]
    search_col = unique_cols[0] if unique_cols else (real_cols[1] if len(real_cols) > 1 else None)
    search_field = to_pascal_case(search_col["COLUMN_NAME"]) if search_col else None
    search_col_name = search_col["COLUMN_NAME"] if search_col else None
    search_go_type = mysql_to_go_type(search_col) if search_col else None

    entity_lower = entity_name.lower()

    lines = []
    lines.append(f"// Package repository 封装 {module_name} 模块的 GORM 数据访问。")
    lines.append("//")
    lines.append("// 设计要点：")
    lines.append("//   - Repository 层通过构造函数接收 `*gorm.DB`，不持有全局实例。")
    lines.append("//   - Repository 方法参数只接收普通 Go struct，不接收 `*gin.Context`。")
    lines.append("//   - 错误返回为 error（不做 HTTP 状态码映射），让 Service / Handler 层负责映射。")
    lines.append("package repository")
    lines.append("")
    lines.append("import (")
    lines.append('\t"context"')
    lines.append('\t"errors"')
    lines.append("")
    lines.append('\t"gorm.io/gorm"')
    lines.append("")
    lines.append(f'\t"{go_pkg}/modules/{module_name}/model"')
    lines.append(")")
    lines.append("")
    lines.append(f"// Err{entity_name}NotFound Repository 层返回的哨兵错误，Service / Handler 层用 `errors.Is` 判断。")
    lines.append(f"var Err{entity_name}NotFound = errors.New(\"{entity_lower} not found\")")
    lines.append("")
    lines.append(f"// Repository 封装 {entity_name} 表的数据访问。")
    lines.append("type Repository struct {")
    lines.append("\tdb *gorm.DB")
    lines.append("}")
    lines.append("")
    lines.append("// New 通过构造函数注入 `*gorm.DB`。")
    lines.append("// 调用方（Service）应传入已开启的连接，Repository 不管理 DB 生命周期。")
    lines.append("func New(db *gorm.DB) *Repository {")
    lines.append("\treturn &Repository{db: db}")
    lines.append("}")
    lines.append("")

    # Create
    lines.append(f"// Create 创建 {entity_lower} 并返回持久化后的完整 {entity_name}（含 ID 和时间戳）。")
    lines.append(f"func (r *Repository) Create(ctx context.Context, {entity_lower} *model.{entity_name}) (*model.{entity_name}, error) {{")
    lines.append(f"\tif err := r.db.WithContext(ctx).Create({entity_lower}).Error; err != nil {{")
    lines.append("\t\treturn nil, err")
    lines.append("\t}")
    lines.append(f"\treturn {entity_lower}, nil")
    lines.append("}")
    lines.append("")

    # FindByID
    lines.append(f"// FindByID 根据主键查询，不存在时返回 Err{entity_name}NotFound。")
    lines.append(f"func (r *Repository) FindByID(ctx context.Context, id {pk_go_type}) (*model.{entity_name}, error) {{")
    lines.append(f"\tvar {entity_lower} model.{entity_name}")
    lines.append(f"\terr := r.db.WithContext(ctx).Where(\"id = ?\", id).First(&{entity_lower}).Error")
    lines.append("\tif err != nil {")
    lines.append("\t\tif errors.Is(err, gorm.ErrRecordNotFound) {")
    lines.append(f"\t\t\treturn nil, Err{entity_name}NotFound")
    lines.append("\t\t}")
    lines.append("\t\treturn nil, err")
    lines.append("\t}")
    lines.append(f"\treturn &{entity_lower}, nil")
    lines.append("}")
    lines.append("")

    # FindBySearchCol（如果有搜索字段）
    if search_col:
        lines.append(f"// FindBy{search_field} 根据 {search_col_name} 查询，不存在返回 nil, nil。")
        lines.append(f"func (r *Repository) FindBy{search_field}(ctx context.Context, {search_col_name} {search_go_type}) (*model.{entity_name}, error) {{")
        lines.append(f"\tvar {entity_lower} model.{entity_name}")
        lines.append(f"\terr := r.db.WithContext(ctx).Where(\"{search_col_name} = ?\", {search_col_name}).First(&{entity_lower}).Error")
        lines.append("\tif err != nil {")
        lines.append("\t\tif errors.Is(err, gorm.ErrRecordNotFound) {")
        lines.append("\t\t\treturn nil, nil")
        lines.append("\t\t}")
        lines.append("\t\treturn nil, err")
        lines.append("\t}")
        lines.append(f"\treturn &{entity_lower}, nil")
        lines.append("}")
        lines.append("")

    # FindPage
    lines.append(f"// FindPage 分页查询 {table_name} 表。")
    lines.append("// 返回 items 列表和符合条件的总数（用于前端计算总页数）。")
    lines.append(f"func (r *Repository) FindPage(ctx context.Context, page, size int) ([]model.{entity_name}, int64, error) {{")
    lines.append(f"\tvar items []model.{entity_name}")
    lines.append("\tvar total int64")
    lines.append("")
    lines.append("\t// 先 count 再分页查询")
    lines.append(f"\tif err := r.db.WithContext(ctx).Model(&model.{entity_name}{{}}).Count(&total).Error; err != nil {{")
    lines.append("\t\treturn nil, 0, err")
    lines.append("\t}")
    lines.append("")
    lines.append("\tif err := r.db.WithContext(ctx).")
    lines.append('\t\tOrder("id DESC").')
    lines.append("\t\tOffset((page - 1) * size).")
    lines.append("\t\tLimit(size).")
    lines.append("\t\tFind(&items).Error; err != nil {")
    lines.append("\t\treturn nil, 0, err")
    lines.append("\t}")
    lines.append("\treturn items, total, nil")
    lines.append("}")
    lines.append("")

    # Update
    lines.append(f"// Update 按 ID 选择性更新。")
    lines.append(f"// 不存在时返回 Err{entity_name}NotFound。")
    lines.append(f"func (r *Repository) Update(ctx context.Context, id {pk_go_type}, updates map[string]any) (*model.{entity_name}, error) {{")
    lines.append(f"\tresult := r.db.WithContext(ctx).Model(&model.{entity_name}{{}}).Where(\"id = ?\", id).Updates(updates)")
    lines.append("\tif result.Error != nil {")
    lines.append("\t\treturn nil, result.Error")
    lines.append("\t}")
    lines.append("\tif result.RowsAffected == 0 {")
    lines.append(f"\t\treturn nil, Err{entity_name}NotFound")
    lines.append("\t}")
    lines.append("\treturn r.FindByID(ctx, id)")
    lines.append("}")
    lines.append("")

    # Delete
    lines.append(f"// Delete 按 ID 删除，不存在时返回 Err{entity_name}NotFound。")
    lines.append(f"func (r *Repository) Delete(ctx context.Context, id {pk_go_type}) error {{")
    lines.append(f"\tresult := r.db.WithContext(ctx).Delete(&model.{entity_name}{{}}, id)")
    lines.append("\tif result.Error != nil {")
    lines.append("\t\treturn result.Error")
    lines.append("\t}")
    lines.append("\tif result.RowsAffected == 0 {")
    lines.append(f"\t\treturn Err{entity_name}NotFound")
    lines.append("\t}")
    lines.append("\treturn nil")
    lines.append("}")

    return "\n".join(lines) + "\n"


def generate_service(module_name: str, entity_name: str, table_name: str, columns: list, go_pkg: str) -> str:
    """生成 service/service.go"""
    gorm_auto_cols = {"created_at", "updated_at", "deleted_at"}
    real_cols = [c for c in columns if c["COLUMN_NAME"] not in gorm_auto_cols]
    pk_col = next((c for c in real_cols if c["COLUMN_KEY"] == "PRI"), None)
    pk_go_type = mysql_to_go_type(pk_col) if pk_col else "uint"

    # 找一个唯一/非主键字段用于唯一性检查
    unique_cols = [c for c in real_cols if c["COLUMN_KEY"] == "UNI"]
    search_col = unique_cols[0] if unique_cols else (real_cols[1] if len(real_cols) > 1 else None)
    search_field = to_pascal_case(search_col["COLUMN_NAME"]) if search_col else None
    search_col_name = search_col["COLUMN_NAME"] if search_col else None
    search_go_type = mysql_to_go_type(search_col) if search_col else None

    create_fields = [c for c in real_cols if c["COLUMN_KEY"] != "PRI"]
    entity_lower = entity_name.lower()

    lines = []
    lines.append(f"// Package service 封装 {module_name} 模块的业务逻辑。")
    lines.append("//")
    lines.append("// 设计要点（与架构原则对齐）：")
    lines.append("//   - Service 层**不接收** `*gin.Context`。")
    lines.append("//     所有方法参数都是 `context.Context` + 普通 Go struct / 基本类型。")
    lines.append("//   - 通过构造函数注入 Repository，不持有全局变量。")
    lines.append("//   - 参数验证、唯一约束检查、错误映射都在 Service 层完成。")
    lines.append("//   - 返回值使用本包定义的哨兵错误，Handler 层用 errors.Is 判断后映射 HTTP 状态码。")
    lines.append("package service")
    lines.append("")
    lines.append("import (")
    lines.append('\t"context"')
    lines.append('\t"errors"')
    lines.append('\t"fmt"')
    lines.append('\t"strconv"')
    lines.append("")
    lines.append(f'\t"{go_pkg}/modules/{module_name}/model"')
    lines.append(f'\t"{go_pkg}/modules/{module_name}/repository"')
    lines.append(")")
    lines.append("")
    lines.append(f"// Service 封装 {module_name} 模块的业务逻辑。")
    lines.append("type Service struct {")
    lines.append("\trepo *repository.Repository")
    lines.append("}")
    lines.append("")
    lines.append("// New 通过构造函数注入 Repository。")
    lines.append("func New(repo *repository.Repository) *Service {")
    lines.append("\treturn &Service{repo: repo}")
    lines.append("}")
    lines.append("")
    lines.append("// 本包定义的哨兵错误，供 Handler 层用 errors.Is 映射 HTTP 状态码。")
    lines.append("var (")
    lines.append(f"\t// Err{entity_name}NotFound {entity_lower} 不存在 → Handler 映射为 404。")
    lines.append(f"\tErr{entity_name}NotFound = repository.Err{entity_name}NotFound")
    lines.append("")
    if search_col:
        lines.append(f"\t// Err{search_field}Conflict 创建时 {search_col_name} 已存在 → Handler 映射为 409。")
        lines.append(f"\tErr{search_field}Conflict = errors.New(\"{search_col_name} already exists\")")
        lines.append("")
    lines.append(f"\t// ErrServiceUnavailable Repository / DB 未初始化 → Handler 映射为 503。")
    lines.append('\tErrServiceUnavailable = errors.New("' + entity_lower + ' service is unavailable")')
    lines.append("")
    lines.append("\t// ErrInvalidPaginationPage page <= 0 → 400。")
    lines.append('\tErrInvalidPaginationPage = errors.New("page must be positive")')
    lines.append("\t// ErrInvalidPaginationSize size <= 0 或 size > 100 → 400。")
    lines.append('\tErrInvalidPaginationSize = errors.New("size must be positive and <= 100")')
    lines.append(")")
    lines.append("")

    # Create
    lines.append(f"// Create{entity_name} 创建 {entity_lower}。")
    lines.append(f"func (s *Service) Create{entity_name}(ctx context.Context, req model.Create{entity_name}Request) (*model.{entity_name}, error) {{")
    lines.append("\tif s.repo == nil {")
    lines.append("\t\treturn nil, ErrServiceUnavailable")
    lines.append("\t}")
    lines.append("")
    if search_col:
        lines.append(f"\t// {search_col_name} 唯一检查")
        lines.append(f"\texisting, err := s.repo.FindBy{search_field}(ctx, req.{search_field})")
        lines.append("\tif err != nil {")
        lines.append(f"\t\treturn nil, fmt.Errorf(\"find by {search_col_name}: %w\", err)")
        lines.append("\t}")
        lines.append("\tif existing != nil {")
        lines.append(f"\t\treturn nil, Err{search_field}Conflict")
        lines.append("\t}")
        lines.append("")
    lines.append(f"\t{entity_lower} := &model.{entity_name}{{")
    for col in create_fields:
        field = to_pascal_case(col["COLUMN_NAME"])
        lines.append(f"\t\t{field}: req.{field},")
    lines.append("\t}")
    lines.append(f"\tcreated, err := s.repo.Create(ctx, {entity_lower})")
    lines.append("\tif err != nil {")
    lines.append(f"\t\treturn nil, fmt.Errorf(\"create {entity_lower}: %w\", err)")
    lines.append("\t}")
    lines.append("\treturn created, nil")
    lines.append("}")
    lines.append("")

    # Get
    lines.append(f"// Get{entity_name} 根据 ID 查询。")
    lines.append(f"func (s *Service) Get{entity_name}(ctx context.Context, id {pk_go_type}) (*model.{entity_name}, error) {{")
    lines.append("\tif s.repo == nil {")
    lines.append("\t\treturn nil, ErrServiceUnavailable")
    lines.append("\t}")
    lines.append(f"\t{entity_lower}, err := s.repo.FindByID(ctx, id)")
    lines.append("\tif err != nil {")
    lines.append("\t\treturn nil, err")
    lines.append("\t}")
    lines.append(f"\treturn {entity_lower}, nil")
    lines.append("}")
    lines.append("")

    # GetByIDStr
    lines.append(f"// Get{entity_name}ByIDStr 供 Handler 层用，把 path param 字符串解析后调用 Get{entity_name}。")
    lines.append(f"func (s *Service) Get{entity_name}ByIDStr(ctx context.Context, idStr string) (*model.{entity_name}, error) {{")
    lines.append(f"\tid, err := strconv.ParseUint(idStr, 10, 0)")
    lines.append("\tif err != nil {")
    lines.append(f"\t\treturn nil, Err{entity_name}NotFound")
    lines.append("\t}")
    lines.append(f"\treturn s.Get{entity_name}(ctx, {pk_go_type}(id))")
    lines.append("}")
    lines.append("")

    # List
    lines.append(f"// List{entity_name} 分页查询。")
    lines.append(f"func (s *Service) List{entity_name}(ctx context.Context, page, size int) (*model.List{entity_name}Response, error) {{")
    lines.append("\tif page <= 0 {")
    lines.append("\t\treturn nil, ErrInvalidPaginationPage")
    lines.append("\t}")
    lines.append("\tif size <= 0 || size > 100 {")
    lines.append("\t\treturn nil, ErrInvalidPaginationSize")
    lines.append("\t}")
    lines.append("\tif s.repo == nil {")
    lines.append("\t\treturn nil, ErrServiceUnavailable")
    lines.append("\t}")
    lines.append("")
    lines.append("\titems, total, err := s.repo.FindPage(ctx, page, size)")
    lines.append("\tif err != nil {")
    lines.append(f"\t\treturn nil, fmt.Errorf(\"list {entity_lower}: %w\", err)")
    lines.append("\t}")
    lines.append(f"\treturn &model.List{entity_name}Response{{")
    lines.append("\t\tItems: items,")
    lines.append("\t\tTotal: total,")
    lines.append("\t\tPage:  page,")
    lines.append("\t\tSize:  size,")
    lines.append("\t}, nil")
    lines.append("}")
    lines.append("")

    # Update
    lines.append(f"// Update{entity_name} 按 ID 更新。支持只更新部分字段。")
    lines.append(f"func (s *Service) Update{entity_name}(ctx context.Context, id {pk_go_type}, req model.Update{entity_name}Request) (*model.{entity_name}, error) {{")
    lines.append("\tif s.repo == nil {")
    lines.append("\t\treturn nil, ErrServiceUnavailable")
    lines.append("\t}")
    lines.append("")
    lines.append("\tupdates := make(map[string]any)")
    for col in create_fields:
        field = to_pascal_case(col["COLUMN_NAME"])
        col_name = col["COLUMN_NAME"]
        lines.append(f"\tif req.{field} != nil {{")
        lines.append(f"\t\tupdates[\"{col_name}\"] = *req.{field}")
        lines.append("\t}")
    lines.append("")
    if search_col:
        lines.append(f"\t// {search_col_name} 冲突检查")
        lines.append(f"\tif req.{search_field} != nil {{")
        lines.append(f"\t\texisting, err := s.repo.FindBy{search_field}(ctx, *req.{search_field})")
        lines.append("\t\tif err != nil {")
        lines.append(f"\t\t\treturn nil, fmt.Errorf(\"find by {search_col_name}: %w\", err)")
        lines.append("\t\t}")
        lines.append("\t\tif existing != nil && existing.ID != id {")
        lines.append(f"\t\t\treturn nil, Err{search_field}Conflict")
        lines.append("\t\t}")
        lines.append("\t}")
        lines.append("")
    lines.append("\tif len(updates) == 0 {")
    lines.append(f"\t\treturn s.Get{entity_name}(ctx, id)")
    lines.append("\t}")
    lines.append("")
    lines.append(f"\t{entity_lower}, err := s.repo.Update(ctx, id, updates)")
    lines.append("\tif err != nil {")
    lines.append("\t\treturn nil, err")
    lines.append("\t}")
    lines.append(f"\treturn {entity_lower}, nil")
    lines.append("}")
    lines.append("")

    # UpdateByIDStr
    lines.append(f"// Update{entity_name}ByIDStr Handler 层友好版本。")
    lines.append(f"func (s *Service) Update{entity_name}ByIDStr(ctx context.Context, idStr string, req model.Update{entity_name}Request) (*model.{entity_name}, error) {{")
    lines.append(f"\tid, err := strconv.ParseUint(idStr, 10, 0)")
    lines.append("\tif err != nil {")
    lines.append(f"\t\treturn nil, Err{entity_name}NotFound")
    lines.append("\t}")
    lines.append(f"\treturn s.Update{entity_name}(ctx, {pk_go_type}(id), req)")
    lines.append("}")
    lines.append("")

    # Delete
    lines.append(f"// Delete{entity_name} 按 ID 删除。")
    lines.append(f"func (s *Service) Delete{entity_name}(ctx context.Context, id {pk_go_type}) error {{")
    lines.append("\tif s.repo == nil {")
    lines.append("\t\treturn ErrServiceUnavailable")
    lines.append("\t}")
    lines.append("\treturn s.repo.Delete(ctx, id)")
    lines.append("}")
    lines.append("")

    # DeleteByIDStr
    lines.append(f"// Delete{entity_name}ByIDStr Handler 层友好版本。")
    lines.append(f"func (s *Service) Delete{entity_name}ByIDStr(ctx context.Context, idStr string) error {{")
    lines.append(f"\tid, err := strconv.ParseUint(idStr, 10, 0)")
    lines.append("\tif err != nil {")
    lines.append(f"\t\treturn Err{entity_name}NotFound")
    lines.append("\t}")
    lines.append(f"\treturn s.Delete{entity_name}(ctx, {pk_go_type}(id))")
    lines.append("}")

    return "\n".join(lines) + "\n"


def generate_handler(module_name: str, entity_name: str, table_name: str, columns: list, go_pkg: str) -> str:
    """生成 handler/handler.go"""
    gorm_auto_cols = {"created_at", "updated_at", "deleted_at"}
    real_cols = [c for c in columns if c["COLUMN_NAME"] not in gorm_auto_cols]
    pk_col = next((c for c in real_cols if c["COLUMN_KEY"] == "PRI"), None)
    pk_go_type = mysql_to_go_type(pk_col) if pk_col else "uint"

    unique_cols = [c for c in real_cols if c["COLUMN_KEY"] == "UNI"]
    search_col = unique_cols[0] if unique_cols else (real_cols[1] if len(real_cols) > 1 else None)
    search_field = to_pascal_case(search_col["COLUMN_NAME"]) if search_col else None
    search_col_name = search_col["COLUMN_NAME"] if search_col else None

    entity_lower = entity_name.lower()
    entity_plural = pluralize(entity_lower)
    api_tag = entity_name.lower()

    lines = []
    lines.append(f"// Package handler 封装 {module_name} 模块的 HTTP Handler。")
    lines.append("//")
    lines.append("// 设计要点：")
    lines.append("//   - Handler 层可以使用 `*gin.Context`。")
    lines.append("//   - 通过构造函数注入 Service，不持有全局变量。")
    lines.append("//   - 错误处理：用 errors.Is 判断 Service 层哨兵错误 → 映射 HTTP 状态码 + 统一 response.Response。")
    lines.append("package handler")
    lines.append("")
    lines.append("import (")
    lines.append('\t"errors"')
    lines.append('\t"net/http"')
    lines.append('\t"strconv"')
    lines.append("")
    lines.append('\t"github.com/gin-gonic/gin"')
    lines.append("")
    lines.append(f'\t"{go_pkg}/modules/{module_name}/model"')
    lines.append(f'\t"{go_pkg}/modules/{module_name}/service"')
    lines.append(f'\t"{go_pkg}/pkg/response"')
    lines.append(")")
    lines.append("")
    lines.append(f"// Handler 封装 {module_name} 模块的所有 HTTP 路由处理函数。")
    lines.append("type Handler struct {")
    lines.append("\tsvc *service.Service")
    lines.append("}")
    lines.append("")
    lines.append("// New 通过构造函数注入 Service。")
    lines.append("func New(svc *service.Service) *Handler {")
    lines.append("\treturn &Handler{svc: svc}")
    lines.append("}")
    lines.append("")

    # Create
    lines.append(f"// Create 处理 POST /api/v1/{entity_plural}。")
    lines.append("//")
    lines.append(f"//\t@Summary\t\t创建 {entity_lower}")
    lines.append(f"//\t@Description\t创建新 {entity_lower}")
    lines.append(f"//\t@Tags\t\t\t{api_tag}")
    lines.append("//\t@Accept\t\t\tjson")
    lines.append("//\t@Produce\t\tjson")
    lines.append(f"//\t@Param\t\t\t{entity_lower}\tbody\t\tmodel.Create{entity_name}Request\ttrue\t\"请求体\"")
    lines.append(f"//\t@Success\t\t201\t\t{{object}}response.Response{{data=model.{entity_name}}}")
    lines.append("//\t@Failure\t\t400\t\t{object}response.Response")
    lines.append("//\t@Failure\t\t409\t\t{object}response.Response")
    lines.append(f"//\t@Router\t\t\t/api/v1/{entity_plural} [post]")
    lines.append("func (h *Handler) Create(c *gin.Context) {")
    lines.append(f"\tvar req model.Create{entity_name}Request")
    lines.append("\tif err := c.ShouldBindJSON(&req); err != nil {")
    lines.append("\t\tresponse.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append("")
    lines.append(f"\t{entity_lower}, err := h.svc.Create{entity_name}(c.Request.Context(), req)")
    lines.append("\tif err != nil {")
    lines.append("\t\th.mapError(c, err)")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append("")
    lines.append('\tc.JSON(http.StatusCreated, response.Response{')
    lines.append('\t\tCode:    http.StatusCreated,')
    lines.append('\t\tMessage: "created",')
    lines.append(f'\t\tData:    {entity_lower},')
    lines.append("\t})")
    lines.append("}")
    lines.append("")

    # Get
    lines.append(f"// Get 处理 GET /api/v1/{entity_plural}/:id。")
    lines.append("//")
    lines.append(f"//\t@Summary\t\t获取单个 {entity_lower}")
    lines.append(f"//\t@Description\t按 ID 获取 {entity_lower}")
    lines.append(f"//\t@Tags\t\t\t{api_tag}")
    lines.append("//\t@Produce\t\tjson")
    lines.append("//\t@Param\t\t\tid\tpath\t\tint\ttrue\t\"ID\"")
    lines.append(f"//\t@Success\t\t200\t{{object}}response.Response{{data=model.{entity_name}}}")
    lines.append("//\t@Failure\t\t404\t{object}response.Response")
    lines.append(f"//\t@Router\t\t\t/api/v1/{entity_plural}/{{id}} [get]")
    lines.append("func (h *Handler) Get(c *gin.Context) {")
    lines.append('\tidStr := c.Param("id")')
    lines.append(f"\t{entity_lower}, err := h.svc.Get{entity_name}ByIDStr(c.Request.Context(), idStr)")
    lines.append("\tif err != nil {")
    lines.append("\t\th.mapError(c, err)")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append(f"\tresponse.OK(c, {entity_lower})")
    lines.append("}")
    lines.append("")

    # List
    lines.append(f"// List 处理 GET /api/v1/{entity_plural}?page=1&size=10。")
    lines.append("//")
    lines.append(f"//\t@Summary\t\t分页查询 {entity_plural}")
    lines.append("//\t@Description\t支持按 page/size 分页")
    lines.append(f"//\t@Tags\t\t\t{api_tag}")
    lines.append("//\t@Produce\t\tjson")
    lines.append("//\t@Param\t\t\tpage\tquery\t\tint\t\tfalse\t\"页码\"")
    lines.append("//\t@Param\t\t\tsize\tquery\t\tint\t\tfalse\t\"每页数量\"")
    lines.append(f"//\t@Success\t\t200\t\t{{object}}response.Response{{data=model.List{entity_name}Response}}")
    lines.append(f"//\t@Router\t\t\t/api/v1/{entity_plural} [get]")
    lines.append("func (h *Handler) List(c *gin.Context) {")
    lines.append("\tpage := 1")
    lines.append("\tsize := 10")
    lines.append('\tif v := c.Query("page"); v != "" {')
    lines.append("\t\tif p, err := strconv.Atoi(v); err == nil {")
    lines.append("\t\t\tpage = p")
    lines.append("\t\t}")
    lines.append("\t}")
    lines.append('\tif v := c.Query("size"); v != "" {')
    lines.append("\t\tif s, err := strconv.Atoi(v); err == nil {")
    lines.append("\t\t\tsize = s")
    lines.append("\t\t}")
    lines.append("\t}")
    lines.append("")
    lines.append(f"\tresp, err := h.svc.List{entity_name}(c.Request.Context(), page, size)")
    lines.append("\tif err != nil {")
    lines.append("\t\th.mapError(c, err)")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append("\tresponse.OK(c, resp)")
    lines.append("}")
    lines.append("")

    # Update
    lines.append(f"// Update 处理 PUT /api/v1/{entity_plural}/:id。")
    lines.append("//")
    lines.append(f"//\t@Summary\t\t更新 {entity_lower}")
    lines.append(f"//\t@Description\t按 ID 更新字段，支持部分更新")
    lines.append(f"//\t@Tags\t\t\t{api_tag}")
    lines.append("//\t@Accept\t\t\tjson")
    lines.append("//\t@Produce\t\tjson")
    lines.append("//\t@Param\t\t\tid\t\tpath\t\t\t\t\t\tint\t\t\t\t\ttrue\t\"ID\"")
    lines.append(f"//\t@Param\t\t\t{entity_lower}\tbody\t\t\t\t\t\tmodel.Update{entity_name}Request\ttrue\t\"更新字段\"")
    lines.append(f"//\t@Success\t\t200\t\t{{object}}response.Response{{data=model.{entity_name}}}")
    lines.append("//\t@Failure\t\t404\t\t{object}response.Response")
    lines.append(f"//\t@Router\t\t\t/api/v1/{entity_plural}/{{id}} [put]")
    lines.append("func (h *Handler) Update(c *gin.Context) {")
    lines.append('\tidStr := c.Param("id")')
    lines.append(f"\tvar req model.Update{entity_name}Request")
    lines.append("\tif err := c.ShouldBindJSON(&req); err != nil {")
    lines.append("\t\tresponse.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append("")
    lines.append(f"\t{entity_lower}, err := h.svc.Update{entity_name}ByIDStr(c.Request.Context(), idStr, req)")
    lines.append("\tif err != nil {")
    lines.append("\t\th.mapError(c, err)")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append(f"\tresponse.OK(c, {entity_lower})")
    lines.append("}")
    lines.append("")

    # Delete
    lines.append(f"// Delete 处理 DELETE /api/v1/{entity_plural}/:id。")
    lines.append("//")
    lines.append(f"//\t@Summary\t\t删除 {entity_lower}")
    lines.append(f"//\t@Description\t按 ID 删除")
    lines.append(f"//\t@Tags\t\t\t{api_tag}")
    lines.append("//\t@Produce\t\tjson")
    lines.append("//\t@Param\t\t\tid\tpath\t\tint\ttrue\t\"ID\"")
    lines.append("//\t@Success\t\t200\t{object}response.Response")
    lines.append("//\t@Failure\t\t404\t{object}response.Response")
    lines.append(f"//\t@Router\t\t\t/api/v1/{entity_plural}/{{id}} [delete]")
    lines.append("func (h *Handler) Delete(c *gin.Context) {")
    lines.append('\tidStr := c.Param("id")')
    lines.append(f"\tif err := h.svc.Delete{entity_name}ByIDStr(c.Request.Context(), idStr); err != nil {{")
    lines.append("\t\th.mapError(c, err)")
    lines.append("\t\treturn")
    lines.append("\t}")
    lines.append("\tresponse.OK(c, nil)")
    lines.append("}")
    lines.append("")

    # mapError
    lines.append("// mapError 将 Service 层的哨兵错误映射为 HTTP 状态码 + 统一响应。")
    lines.append("// 未识别的错误一律按 500 处理。")
    lines.append("func (h *Handler) mapError(c *gin.Context, err error) {")
    lines.append("\tswitch {")
    lines.append(f"\tcase errors.Is(err, service.Err{entity_name}NotFound):")
    lines.append("\t\tresponse.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())")
    if search_col:
        lines.append(f"\tcase errors.Is(err, service.Err{search_field}Conflict):")
        lines.append("\t\tresponse.Error(c, http.StatusConflict, http.StatusConflict, err.Error())")
    lines.append("\tcase errors.Is(err, service.ErrServiceUnavailable):")
    lines.append("\t\tresponse.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())")
    lines.append("\tcase errors.Is(err, service.ErrInvalidPaginationPage),")
    lines.append("\t\terrors.Is(err, service.ErrInvalidPaginationSize):")
    lines.append("\t\tresponse.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())")
    lines.append("\tdefault:")
    lines.append("\t\tresponse.Fail(c, err)")
    lines.append("\t}")
    lines.append("}")

    return "\n".join(lines) + "\n"


def generate_routes(module_name: str, entity_name: str, table_name: str, columns: list, go_pkg: str) -> str:
    """生成 routes.go"""
    entity_lower = entity_name.lower()
    entity_plural = pluralize(entity_lower)

    lines = []
    lines.append(f"// Package {module_name} 是 {module_name} 业务模块。")
    lines.append("//")
    lines.append("// 目录结构：")
    lines.append("//")
    lines.append("//\tmodel/       GORM Model 和请求/响应 DTO（纯数据结构）")
    lines.append("//\trepository/  GORM 数据访问封装（不依赖 gin.Context）")
    lines.append("//\tservice/     业务逻辑 + 参数验证 + 错误映射（不依赖 gin.Context）")
    lines.append("//\thandler/     HTTP Handler（可使用 gin.Context）")
    lines.append("//\troutes.go    RegisterRoutes 将 Handler 绑定到 Gin Engine")
    lines.append("//")
    lines.append("// 依赖方向：handler → service → repository → db.DB")
    lines.append("//         每层都通过构造函数接收下层依赖，无全局单例。")
    lines.append(f"package {module_name}")
    lines.append("")
    lines.append("import (")
    lines.append('\t"github.com/gin-gonic/gin"')
    lines.append('\t"gorm.io/gorm"')
    lines.append("")
    lines.append(f'\t"{go_pkg}/modules/{module_name}/handler"')
    lines.append(f'\t"{go_pkg}/modules/{module_name}/repository"')
    lines.append(f'\t"{go_pkg}/modules/{module_name}/service"')
    lines.append(")")
    lines.append("")
    lines.append("// RegisterRoutes 按 Handler → Service → Repository 组装模块并注册路由。")
    lines.append("// db 为 nil（DB disabled）时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable")
    lines.append("// → Handler 映射为 503，不 panic。")
    lines.append("func RegisterRoutes(router *gin.Engine, db *gorm.DB) {")
    lines.append("\tvar repo *repository.Repository")
    lines.append("\tif db != nil {")
    lines.append("\t\trepo = repository.New(db)")
    lines.append("\t}")
    lines.append("\tsvc := service.New(repo)")
    lines.append("\th := handler.New(svc)")
    lines.append("")
    lines.append(f'\tg := router.Group("/api/v1/{entity_plural}")')
    lines.append("\t{")
    lines.append('\t\tg.POST("", h.Create)')
    lines.append('\t\tg.GET("", h.List)')
    lines.append('\t\tg.GET("/:id", h.Get)')
    lines.append('\t\tg.PUT("/:id", h.Update)')
    lines.append('\t\tg.DELETE("/:id", h.Delete)')
    lines.append("\t}")
    lines.append("}")

    return "\n".join(lines) + "\n"


# ============================================================================
# 主入口
# ============================================================================

def main():
    parser = argparse.ArgumentParser(description="根据数据库表结构生成 Go 业务模块代码")
    parser.add_argument("--module", required=True, help="模块名，如 product")
    parser.add_argument("--table", required=True, help="数据库表名，如 products")
    parser.add_argument("--entity", default=None, help="实体名（默认根据模块名推导，如 Product）")
    parser.add_argument("--dsn", default=None, help="MySQL DSN，不传则从 config.yaml 读取")
    parser.add_argument("--output", default=None, help="输出目录（默认 modules/<module>）")
    args = parser.parse_args()

    module_name = args.module.lower().strip()
    table_name = args.table.lower().strip()
    entity_name = args.entity or to_pascal_case(module_name)
    go_pkg = "github.com/youyun/dms-server-api"

    # 1. 获取 DSN
    dsn = args.dsn or read_dsn_from_config()
    if not dsn:
        print("ERROR: 无法获取数据库 DSN", file=sys.stderr)
        print("  请通过以下方式之一提供:", file=sys.stderr)
        print("  1. configs/config.yaml 中的 database.dsn", file=sys.stderr)
        print("  2. 环境变量 APP_DATABASE_DSN", file=sys.stderr)
        print('  3. 命令行参数 --dsn "user:pass@tcp(host:port)/dbname?charset=utf8mb4"', file=sys.stderr)
        sys.exit(1)

    # 2. 连接数据库
    conn = connect_db(dsn)

    # 3. 解析 database 名
    try:
        db_params = parse_dsn(dsn)
        database_name = db_params["database"]
    except ValueError as e:
        print(f"ERROR: {e}", file=sys.stderr)
        sys.exit(1)

    # 4. 获取表结构
    columns = get_table_columns(conn, table_name, database_name)
    conn.close()

    print(f"INFO: 表 '{table_name}' 共 {len(columns)} 个字段")
    for col in columns:
        go_type = mysql_to_go_type(col)
        print(f"  - {col['COLUMN_NAME']:20s} {col['COLUMN_TYPE']:20s} → {go_type}")

    # 5. 生成代码
    out_base = Path(args.output) if args.output else Path("modules") / module_name
    out_base = Path.cwd() / out_base

    files = {
        out_base / "model" / f"{module_name}.go": generate_model(module_name, entity_name, table_name, columns, go_pkg),
        out_base / "repository" / "repository.go": generate_repository(module_name, entity_name, table_name, columns, go_pkg),
        out_base / "service" / "service.go": generate_service(module_name, entity_name, table_name, columns, go_pkg),
        out_base / "handler" / "handler.go": generate_handler(module_name, entity_name, table_name, columns, go_pkg),
        out_base / "routes.go": generate_routes(module_name, entity_name, table_name, columns, go_pkg),
    }

    print(f"\nINFO: 生成模块 '{module_name}' 代码到 {out_base}")
    for path, content in files.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
        print(f"  ✓ {path.relative_to(Path.cwd())}")

    print(f"\nDONE! 模块 '{module_name}' 生成完成。")
    print(f"  下一步: 在 cmd/service/main.go 或路由注册处添加:")
    print(f'    {module_name}.RegisterRoutes(router, db.DB)')


if __name__ == "__main__":
    main()
