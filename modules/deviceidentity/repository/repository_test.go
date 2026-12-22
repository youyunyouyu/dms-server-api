package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/deviceidentity/model"
)

// testDB 返回一个 sqlite 内存库，并建好设备身份相关表。
// wm_device 用 model.DeviceInsert 的列定义建表（与存量表结构对齐）。
func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", name)

	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	// 单连接：sqlite 不支持 FOR UPDATE，用连接串行化保证并发语义可测
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&model.DeviceType{},
		&model.MidSequence{},
		&model.ActivationCode{},
		&model.Credential{},
		&model.Fingerprint{},
		&model.DeviceInsert{},
	); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func seedBase(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Create(&model.DeviceType{
		DeviceType: model.DeviceTypeMobileCaseMachine,
		Name:       "手机壳机",
		TypeCode:   "SJK",
	}).Error; err != nil {
		t.Fatalf("seed device type: %v", err)
	}
	if err := db.Create(&model.MidSequence{ID: 1, CurrentValue: 0}).Error; err != nil {
		t.Fatalf("seed mid sequence: %v", err)
	}
}

func TestNextMIDSequence(t *testing.T) {
	db := testDB(t)
	seedBase(t, db)
	repo := New(db)
	ctx := context.Background()

	for want := 1; want <= 3; want++ {
		got, err := repo.NextMIDSequence(ctx)
		if err != nil {
			t.Fatalf("NextMIDSequence() error = %v", err)
		}
		if got != want {
			t.Fatalf("NextMIDSequence() = %d, want %d", got, want)
		}
	}

	// 达到上限后拒绝分配
	if err := db.Model(&model.MidSequence{}).Where("id = ?", 1).
		Update("current_value", MaxMIDSequence).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.NextMIDSequence(ctx); !errors.Is(err, ErrMIDSequenceExhausted) {
		t.Fatalf("NextMIDSequence() error = %v, want ErrMIDSequenceExhausted", err)
	}
}

func TestNextMIDSequenceWithoutRow(t *testing.T) {
	db := testDB(t)
	repo := New(db)

	if _, err := repo.NextMIDSequence(context.Background()); !errors.Is(err, ErrMIDSequenceUnavailable) {
		t.Fatalf("NextMIDSequence() error = %v, want ErrMIDSequenceUnavailable", err)
	}
}

func TestActivationCodeLifecycle(t *testing.T) {
	db := testDB(t)
	seedBase(t, db)
	repo := New(db)
	ctx := context.Background()

	codes := []*model.ActivationCode{
		{CodeHash: strings.Repeat("a", 64), DeviceType: model.DeviceTypeMobileCaseMachine, Status: 1, ExpiresAt: time.Now().Add(time.Hour)},
		{CodeHash: strings.Repeat("b", 64), DeviceType: model.DeviceTypeMobileCaseMachine, Status: 1, ExpiresAt: time.Now().Add(time.Hour)},
	}
	if err := repo.CreateActivationCodes(ctx, codes); err != nil {
		t.Fatalf("CreateActivationCodes() error = %v", err)
	}
	if codes[0].ID == 0 {
		t.Fatal("expected generated ID")
	}

	found, err := repo.FindActivationCodeByHashForUpdate(ctx, codes[0].CodeHash)
	if err != nil {
		t.Fatalf("FindActivationCodeByHashForUpdate() error = %v", err)
	}
	if found.ID != codes[0].ID {
		t.Fatalf("found id = %d, want %d", found.ID, codes[0].ID)
	}

	items, total, err := repo.ListActivationCodes(ctx, "1", model.DeviceTypeMobileCaseMachine, 1, 10)
	if err != nil {
		t.Fatalf("ListActivationCodes() error = %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("list total = %d items = %d, want 2/2", total, len(items))
	}

	if err := repo.RevokeActivationCode(ctx, codes[1].ID); err != nil {
		t.Fatalf("RevokeActivationCode() error = %v", err)
	}
	if err := repo.RevokeActivationCode(ctx, codes[1].ID); !errors.Is(err, ErrActivationCodeNotRevocable) {
		t.Fatalf("second revoke error = %v, want ErrActivationCodeNotRevocable", err)
	}
}

func TestConsumeActivationCodeOnlyOnce(t *testing.T) {
	db := testDB(t)
	seedBase(t, db)
	repo := New(db)
	ctx := context.Background()

	code := &model.ActivationCode{
		CodeHash:   strings.Repeat("c", 64),
		DeviceType: model.DeviceTypeMobileCaseMachine,
		Status:     model.ActivationCodeStatusPending,
		ExpiresAt:  time.Now().Add(time.Hour),
	}
	if err := repo.CreateActivationCodes(ctx, []*model.ActivationCode{code}); err != nil {
		t.Fatal(err)
	}

	if err := repo.ConsumeActivationCode(ctx, code.ID, "SJK600001", "key-1"); err != nil {
		t.Fatalf("first consume error = %v", err)
	}
	if err := repo.ConsumeActivationCode(ctx, code.ID, "SJK600002", "key-2"); !errors.Is(err, ErrActivationCodeNotFound) {
		t.Fatalf("second consume error = %v, want ErrActivationCodeNotFound", err)
	}

	latest, err := repo.FindActivationCodeByID(ctx, code.ID)
	if err != nil {
		t.Fatal(err)
	}
	if latest.Status != model.ActivationCodeStatusUsed {
		t.Fatalf("status = %d, want used", latest.Status)
	}
	if latest.UsedMid == nil || *latest.UsedMid != "SJK600001" {
		t.Fatal("used_mid should be recorded")
	}
}

func TestCredentialAndFingerprint(t *testing.T) {
	db := testDB(t)
	seedBase(t, db)
	repo := New(db)
	ctx := context.Background()

	cred := &model.Credential{
		Mid: "SJK600001", KeyID: "key-1", Algorithm: "Ed25519",
		PublicKey: "cHVibGlj", Status: model.CredentialStatusActive,
	}
	if err := repo.CreateCredential(ctx, cred); err != nil {
		t.Fatalf("CreateCredential() error = %v", err)
	}

	found, err := repo.FindCredentialByKeyID(ctx, "key-1")
	if err != nil || found == nil {
		t.Fatalf("FindCredentialByKeyID() = %v, %v", found, err)
	}
	missing, err := repo.FindCredentialByKeyID(ctx, "nope")
	if err != nil || missing != nil {
		t.Fatalf("missing credential = %v, %v; want nil, nil", missing, err)
	}

	has, err := repo.HasActiveCredential(ctx, "SJK600001")
	if err != nil || !has {
		t.Fatalf("HasActiveCredential() = %v, %v; want true", has, err)
	}

	detail := `{"os":"Windows"}`
	if err := repo.CreateFingerprint(ctx, &model.Fingerprint{
		Mid: "SJK600001", Fingerprint: "fp-1", Type: "windows", Detail: &detail,
	}); err != nil {
		t.Fatalf("CreateFingerprint() error = %v", err)
	}
	fps, err := repo.ListFingerprintsByMid(ctx, "SJK600001")
	if err != nil || len(fps) != 1 {
		t.Fatalf("ListFingerprintsByMid() len = %d, err = %v", len(fps), err)
	}
	if fps[0].Detail == nil || *fps[0].Detail != detail {
		t.Fatal("fingerprint detail should round-trip")
	}

	if err := repo.RevokeCredential(ctx, "key-1"); err != nil {
		t.Fatalf("RevokeCredential() error = %v", err)
	}
	has, err = repo.HasActiveCredential(ctx, "SJK600001")
	if err != nil || has {
		t.Fatalf("HasActiveCredential() after revoke = %v, %v; want false", has, err)
	}
	creds, err := repo.ListCredentialsByMid(ctx, "SJK600001")
	if err != nil || len(creds) != 1 {
		t.Fatalf("ListCredentialsByMid() len = %d, err = %v", len(creds), err)
	}
	if creds[0].Status != model.CredentialStatusRevoked {
		t.Fatal("credential should be revoked but retained")
	}
}

func TestDeviceCRUD(t *testing.T) {
	db := testDB(t)
	seedBase(t, db)
	repo := New(db)
	ctx := context.Background()

	device := &model.DeviceInsert{
		Mid:          "SJK600001",
		DeviceName:   "SJK600001",
		DeviceType:   model.DeviceTypeMobileCaseMachine,
		OnlineStatus: "offline",
		Status:       model.DeviceStatusActive,
	}
	if err := repo.CreateDevice(ctx, device); err != nil {
		t.Fatalf("CreateDevice() error = %v", err)
	}
	if device.ID == 0 {
		t.Fatal("expected generated device ID")
	}

	found, err := repo.FindDeviceByMid(ctx, "SJK600001")
	if err != nil || found == nil {
		t.Fatalf("FindDeviceByMid() = %v, %v", found, err)
	}
	if found.Status != model.DeviceStatusActive {
		t.Fatalf("status = %q, want active", found.Status)
	}

	if err := repo.UpdateDeviceStatus(ctx, "SJK600001", model.DeviceStatusDisabled); err != nil {
		t.Fatalf("UpdateDeviceStatus() error = %v", err)
	}
	found, _ = repo.FindDeviceByMid(ctx, "SJK600001")
	if found.Status != model.DeviceStatusDisabled {
		t.Fatalf("status = %q, want disabled", found.Status)
	}

	if err := repo.UpdateDeviceStatus(ctx, "SJK609999", model.DeviceStatusActive); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("UpdateDeviceStatus() missing error = %v, want ErrDeviceNotFound", err)
	}

	missing, err := repo.FindDeviceByMid(ctx, "SJK609999")
	if err != nil || missing != nil {
		t.Fatalf("FindDeviceByMid() missing = %v, %v; want nil, nil", missing, err)
	}
}

func TestTransactionRollback(t *testing.T) {
	db := testDB(t)
	seedBase(t, db)
	repo := New(db)
	ctx := context.Background()

	wantErr := errors.New("boom")
	err := repo.Transaction(ctx, func(tx *Repository) error {
		if err := tx.CreateCredential(ctx, &model.Credential{
			Mid: "SJK600001", KeyID: "key-rollback", Algorithm: "Ed25519",
			PublicKey: "cHVibGlj", Status: model.CredentialStatusActive,
		}); err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Transaction() error = %v, want %v", err, wantErr)
	}

	cred, err := repo.FindCredentialByKeyID(ctx, "key-rollback")
	if err != nil || cred != nil {
		t.Fatalf("credential after rollback = %v, %v; want nil", cred, err)
	}
}
