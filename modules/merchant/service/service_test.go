package service

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/repository"
	usermodel "dms-server-api/modules/user/model"
)

// testService 返回基于 sqlite 内存库的 Service（含 wm_merchant / wm_users 两张表）。
func testService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &usermodel.User{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return New(repository.New(db)), db
}

// TestCreateMerchantCreatesOwnerUser 验证创建商户时同事务建出店主用户并双向绑定。
func TestCreateMerchantCreatesOwnerUser(t *testing.T) {
	svc, db := testService(t)
	ctx := context.Background()

	resp, err := svc.CreateMerchant(ctx, model.CreateMerchantRequest{
		Name:         "Acme",
		ContactName:  "Owner",
		ContactPhone: "13800000000",
		ContactEmail: "owner@example.com",
	})
	if err != nil {
		t.Fatalf("create merchant: %v", err)
	}
	if resp.ID == 0 || resp.UserID == 0 {
		t.Fatalf("merchant id=%d user_id=%d, want both non-zero", resp.ID, resp.UserID)
	}
	if len(resp.InitialPassword) != 12 {
		t.Errorf("initial password len = %d, want 12", len(resp.InitialPassword))
	}

	var user usermodel.User
	if err := db.Where("id = ?", resp.UserID).First(&user).Error; err != nil {
		t.Fatalf("find owner user: %v", err)
	}
	if user.Type != usermodel.UserTypeMerchant || user.Role != "merchant_owner" {
		t.Errorf("owner type/role = %q/%q, want merchant/owner", user.Type, user.Role)
	}
	if user.MerchantID != resp.ID {
		t.Errorf("owner merchant_id = %d, want %d", user.MerchantID, resp.ID)
	}

	// 商户端登录靠 wm_users.merchant_id 解析，校验解析结果
	merchantID, name, err := svc.ResolveMerchantID(ctx, user.ID)
	if err != nil || merchantID != resp.ID || name != "Acme" {
		t.Fatalf("resolve = (%d, %q, %v), want (%d, Acme, nil)", merchantID, name, err, resp.ID)
	}
}

// TestResolveMerchantIDRejectsDisabledMerchant 验证商户停用后店主无法登录商户端。
func TestResolveMerchantIDRejectsDisabledMerchant(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()

	resp, err := svc.CreateMerchant(ctx, model.CreateMerchantRequest{
		Name:         "Acme",
		ContactEmail: "owner@example.com",
	})
	if err != nil {
		t.Fatalf("create merchant: %v", err)
	}

	disabled := "disabled"
	if _, err := svc.UpdateMerchantByIDStr(ctx, strID(resp.ID), model.UpdateMerchantRequest{Status: &disabled}); err != nil {
		t.Fatalf("disable merchant: %v", err)
	}

	merchantID, _, err := svc.ResolveMerchantID(ctx, uint(resp.UserID))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if merchantID != 0 {
		t.Fatalf("merchantID = %d, want 0 (login rejected)", merchantID)
	}
}

func strID(id uint64) string { return strconv.FormatUint(id, 10) }

// TestCreateMerchantRollsBackOnInvalidOwnerEmail 验证店主邮箱非法时整个事务回滚。
func TestCreateMerchantRollsBackOnInvalidOwnerEmail(t *testing.T) {
	svc, db := testService(t)

	_, err := svc.CreateMerchant(context.Background(), model.CreateMerchantRequest{
		Name:         "Acme",
		ContactEmail: "not-an-email",
	})
	if !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("err = %v, want ErrInvalidEmail", err)
	}

	var count int64
	if err := db.Model(&model.Merchant{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Errorf("merchant count = %d, want 0 (transaction rolled back)", count)
	}
}
