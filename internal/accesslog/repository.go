package accesslog

import (
	"context"

	"gorm.io/gorm"
)

// Repository 封装 sys_api_access_logs 的写入。
// 只提供批量写入：访问日志是纯 append-only 数据，不需要查询/更新接口。
type Repository struct {
	db *gorm.DB
}

// NewRepository 通过构造函数注入 *gorm.DB，复用项目现有连接池。
// db 为 nil（DB 未启用）时 Insert 返回 ErrNoDB。
func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// ErrNoDB 表示数据库未初始化。
var ErrNoDB = gorm.ErrInvalidDB

// Insert 一次多行 INSERT 写入一批日志（非逐条）。
func (r *Repository) Insert(ctx context.Context, logs []*AccessLog) error {
	if len(logs) == 0 {
		return nil
	}
	if r.db == nil {
		return ErrNoDB
	}
	return r.db.WithContext(ctx).Create(&logs).Error
}
