package accesslog

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&AccessLog{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func TestRepositoryInsertBatch(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	logs := []*AccessLog{
		{RequestID: "r1", Audience: AudiencePlatform, Method: "POST", URL: "/api/platform/v1/users", StatusCode: 200},
		{RequestID: "r2", Audience: AudienceMerchant, Method: "PUT", URL: "/api/merchant/v1/profile", StatusCode: 400},
	}
	if err := repo.Insert(ctx, logs); err != nil {
		t.Fatalf("insert: %v", err)
	}

	var count int64
	if err := db.Model(&AccessLog{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}

	var got AccessLog
	if err := db.Where("request_id = ?", "r2").First(&got).Error; err != nil {
		t.Fatalf("find: %v", err)
	}
	if got.Audience != AudienceMerchant || got.StatusCode != 400 {
		t.Fatalf("unexpected row: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("created_at should be filled")
	}
	if got.ActorID != nil || got.MerchantID != nil {
		t.Fatal("unauthenticated actor fields should be NULL")
	}
}

func TestRepositoryInsertEmpty(t *testing.T) {
	repo := NewRepository(testDB(t))
	if err := repo.Insert(context.Background(), nil); err != nil {
		t.Fatalf("empty insert should be no-op, got %v", err)
	}
}
