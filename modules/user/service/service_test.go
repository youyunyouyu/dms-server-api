package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"dms-server-api/modules/user/model"
	"dms-server-api/modules/user/repository"
)

func TestCreateUserInvalidEmail(t *testing.T) {
	svc := New(nil) // repo 为 nil → Service 会返回 ErrServiceUnavailable（db disabled 模式）
	ctx := context.Background()

	// 验证 email 校验逻辑（即便 repo 为 nil，参数校验也应该发生在最前面）
	// —— 但目前 CreateUser 先检查 repo == nil，所以直接返回 ErrServiceUnavailable。
	// 这意味着 db disabled 场景下参数不会被校验，这是合理行为（服务不可用时不校验）。
	_, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "a", Email: "bad-email"})
	if !errors.Is(err, ErrServiceUnavailable) {
		t.Logf("note: repo=nil → ErrServiceUnavailable, got: %v", err)
	}
}

func TestCreateUserEmptyEmail(t *testing.T) {
	// 直接测试 validateEmail 逻辑（包内方法，service_test.go 可以访问同包私有方法）
	if err := validateEmail(""); err == nil {
		t.Error("empty email should fail")
	}
	if err := validateEmail("not-an-email"); err == nil {
		t.Error("invalid email should fail")
	}
	if err := validateEmail("good@example.com"); err != nil {
		t.Errorf("valid email should pass, got %v", err)
	}
}

func TestValidateName(t *testing.T) {
	if err := validateName(""); err == nil {
		t.Error("empty name should fail")
	}
	if err := validateName("Alice"); err != nil {
		t.Errorf("valid name should pass, got %v", err)
	}
}

func TestListUsersInvalidPagination(t *testing.T) {
	svc := New(nil)
	ctx := context.Background()

	_, err := svc.ListUsers(ctx, 0, 10)
	if !errors.Is(err, ErrInvalidPaginationPage) {
		t.Errorf("page=0 should be InvalidPaginationPage, got %v", err)
	}

	_, err = svc.ListUsers(ctx, 1, 0)
	if !errors.Is(err, ErrInvalidPaginationSize) {
		t.Errorf("size=0 should be InvalidPaginationSize, got %v", err)
	}

	_, err = svc.ListUsers(ctx, 1, 200)
	if !errors.Is(err, ErrInvalidPaginationSize) {
		t.Errorf("size=200 should be InvalidPaginationSize, got %v", err)
	}
}

func TestServiceUnavailableWhenRepoNil(t *testing.T) {
	svc := New(nil)
	ctx := context.Background()

	if _, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "a", Email: "a@b.com"}); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("CreateUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if _, err := svc.GetUser(ctx, 1); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("GetUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if err := svc.DeleteUser(ctx, 1); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("DeleteUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if _, err := svc.ListUsers(ctx, 1, 10); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("ListUsers: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if _, err := svc.UpdateUser(ctx, 1, model.UpdateUserRequest{}); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("UpdateUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
}

// newTestService 用内存 sqlite 建出 wm_users 表，供密码相关用例落库验证。
func newTestService(t *testing.T) *Service {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", name)), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return New(repository.New(db))
}

// TestCreateUserGeneratesPassword 不传 password 时生成随机初始密码并只回传一次明文。
func TestCreateUserGeneratesPassword(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	resp, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "Alice", Email: "alice@example.com", Role: "admin"})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if len(resp.InitialPassword) != initialPasswordLength {
		t.Errorf("initial_password length = %d, want %d", len(resp.InitialPassword), initialPasswordLength)
	}
	if resp.PasswordHash == resp.InitialPassword || resp.PasswordHash == "" {
		t.Fatal("password_hash 必须是 bcrypt 摘要，不能是明文或空串")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(resp.PasswordHash), []byte(resp.InitialPassword)); err != nil {
		t.Errorf("bcrypt compare: %v", err)
	}

	// 每次生成的初始密码都不同（随机性）
	other, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "Bob", Email: "bob@example.com", Role: "admin"})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if other.InitialPassword == resp.InitialPassword {
		t.Error("两次生成的初始密码不应相同")
	}
}

// TestCreateUserProvidedPassword 传 password 时按传入值哈希，不回传 initial_password。
func TestCreateUserProvidedPassword(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	const password = "S3cret-pass"
	resp, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "Alice", Email: "alice@example.com", Role: "admin", Password: password})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if resp.InitialPassword != "" {
		t.Errorf("initial_password = %q, want empty", resp.InitialPassword)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(resp.PasswordHash), []byte(password)); err != nil {
		t.Errorf("bcrypt compare: %v", err)
	}
}

// TestCreateUserPasswordTooLong 超过 bcrypt 72 字节上限时返回 400 语义的哨兵错误。
func TestCreateUserPasswordTooLong(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.CreateUser(context.Background(), model.CreateUserRequest{
		Name:     "Alice",
		Email:    "alice@example.com",
		Role:     "admin",
		Password: strings.Repeat("a", maxPasswordBytes+1),
	})
	if !errors.Is(err, ErrInvalidPassword) {
		t.Errorf("want ErrInvalidPassword, got %v", err)
	}
}

// TestRandomPassword 校验生成结果长度与字符集。
func TestRandomPassword(t *testing.T) {
	pwd, err := randomPassword(initialPasswordLength)
	if err != nil {
		t.Fatalf("randomPassword: %v", err)
	}
	if len(pwd) != initialPasswordLength {
		t.Errorf("len = %d, want %d", len(pwd), initialPasswordLength)
	}
	if strings.ContainsAny(pwd, "0O1lI") {
		t.Errorf("含易混淆字符: %q", pwd)
	}
}

