package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	goredislib "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"dms-server-api/internal/auth"
	goredis "dms-server-api/internal/redis"
	"dms-server-api/modules/deviceidentity/crypto"
	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/repository"
)

const (
	testChallengeTTL = 60 * time.Second
	testTokenTTL     = time.Hour
)

// testEnv 聚合服务层测试所需的全部依赖。
type testEnv struct {
	db           *gorm.DB
	repo         *repository.Repository
	jwt          *auth.Manager
	enrollment   *EnrollmentService
	activation   *ActivationCodeService
	authSvc      *AuthService
	credential   *CredentialService
	challengeTTL time.Duration
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWithRedis(t, true)
}

func newTestEnvWithRedis(t *testing.T, withRedis bool) *testEnv {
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

	deviceTypes := []model.DeviceType{
		{DeviceType: model.DeviceTypeMobileCaseMachine, Name: "手机壳机", TypeCode: "SJK"},
		{DeviceType: model.DeviceTypePuzzleMachine, Name: "拼图机", TypeCode: "PTJ"},
	}
	if err := db.Create(&deviceTypes).Error; err != nil {
		t.Fatalf("seed device types: %v", err)
	}
	if err := db.Create(&model.MidSequence{ID: 1, CurrentValue: 0}).Error; err != nil {
		t.Fatalf("seed mid sequence: %v", err)
	}

	repo := repository.New(db)
	jwtMgr := auth.NewManager("test-secret", "dms-test", time.Hour, 24*time.Hour)

	var store *goredis.ChallengeStore
	if withRedis {
		mr := miniredis.RunT(t)
		rdb := goredislib.NewClient(&goredislib.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		store = goredis.NewChallengeStore(&goredis.Client{Client: rdb})
	} else {
		store = goredis.NewChallengeStore(nil)
	}

	return &testEnv{
		db:           db,
		repo:         repo,
		jwt:          jwtMgr,
		enrollment:   NewEnrollmentService(repo, nil),
		activation:   NewActivationCodeService(repo, nil),
		authSvc:      NewAuthService(repo, store, jwtMgr, testChallengeTTL, testTokenTTL),
		credential:   NewCredentialService(repo, nil),
		challengeTTL: testChallengeTTL,
	}
}

// issueCode 通过管理端服务生成一个激活码，返回明文与 ID。
func (e *testEnv) issueCode(t *testing.T, deviceType string, mid *string) (string, uint64) {
	t.Helper()
	resp, err := e.activation.Generate(context.Background(), model.GenerateActivationCodesRequest{
		DeviceType: deviceType,
		Quantity:   1,
		ExpiresAt:  time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
		Mid:        mid,
	}, nil)
	if err != nil {
		t.Fatalf("generate activation code: %v", err)
	}
	return resp.Items[0].ActivationCode, resp.Items[0].ID
}

// createDevice 直接写入一台设备，用于预绑定/认证场景。
func (e *testEnv) createDevice(t *testing.T, mid, deviceType, status string) {
	t.Helper()
	device := &model.DeviceInsert{
		Mid:                mid,
		DeviceName:         mid,
		DeviceType:         deviceType,
		DevicePasswordHash: "hashed",
		OnlineStatus:       "offline",
		Status:             status,
	}
	if err := e.repo.CreateDevice(context.Background(), device); err != nil {
		t.Fatalf("create device: %v", err)
	}
}

// enrollAndAuth 注册设备并取回明文公钥私钥与设备信息。
func (e *testEnv) enroll(t *testing.T, deviceType string) (model.EnrollResponse, ed25519.PrivateKey, string) {
	t.Helper()
	code, _ := e.issueCode(t, deviceType, nil)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	resp, err := e.enrollment.Enroll(context.Background(), model.EnrollRequest{
		ActivationCode:  code,
		PublicKey:       pubB64,
		Fingerprint:     "fp-test",
		FingerprintType: "windows",
		DeviceInfo:      map[string]any{"os": "Windows 11"},
	})
	if err != nil {
		t.Fatalf("enroll: %v", err)
	}
	return *resp, priv, pubB64
}

// sign 用私钥对标准 payload 签名并做 Base64 编码。
func sign(t *testing.T, priv ed25519.PrivateKey, mid, keyID, nonce string) string {
	t.Helper()
	payload := crypto.BuildAuthPayload(mid, keyID, nonce)
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))
}

// sequenceValue 读取当前全局序号。
func (e *testEnv) sequenceValue(t *testing.T) int {
	t.Helper()
	var seq model.MidSequence
	if err := e.db.Where("id = ?", 1).First(&seq).Error; err != nil {
		t.Fatalf("load mid sequence: %v", err)
	}
	return seq.CurrentValue
}

func TestEnrollUnboundSuccess(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	code, codeID := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	resp, err := env.enrollment.Enroll(ctx, model.EnrollRequest{
		ActivationCode:  code,
		PublicKey:       pubB64,
		Fingerprint:     "fp-1",
		FingerprintType: "windows",
		DeviceInfo:      map[string]any{"os": "Windows 11"},
		DeviceName:      "1号机",
		ShopID:          100,
	})
	if err != nil {
		t.Fatalf("Enroll() error = %v", err)
	}

	if resp.Mid != "SJK600001" {
		t.Fatalf("mid = %q, want SJK600001", resp.Mid)
	}
	if resp.KeyID == "" || resp.DeviceType != model.DeviceTypeMobileCaseMachine || resp.Status != "registered" {
		t.Fatalf("unexpected response: %+v", resp)
	}

	device, err := env.repo.FindDeviceByMid(ctx, resp.Mid)
	if err != nil || device == nil {
		t.Fatalf("device = %v, err = %v", device, err)
	}
	if device.Status != model.DeviceStatusActive || device.ShopID != 100 {
		t.Fatalf("device status/shop = %q/%d", device.Status, device.ShopID)
	}

	var stored model.DeviceInsert
	if err := env.db.Where("mid = ?", resp.Mid).First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.DevicePasswordHash != "" {
		t.Fatal("activation-code enrollment must not set a password hash")
	}

	cred, err := env.repo.FindCredentialByKeyID(ctx, resp.KeyID)
	if err != nil || cred == nil {
		t.Fatalf("credential = %v, err = %v", cred, err)
	}
	if cred.PublicKey != pubB64 || cred.Mid != resp.Mid || cred.Status != model.CredentialStatusActive {
		t.Fatalf("unexpected credential: %+v", cred)
	}

	fps, err := env.repo.ListFingerprintsByMid(ctx, resp.Mid)
	if err != nil || len(fps) != 1 {
		t.Fatalf("fingerprints len = %d, err = %v", len(fps), err)
	}
	if fps[0].Detail == nil || !strings.Contains(*fps[0].Detail, "Windows 11") {
		t.Fatal("fingerprint detail should contain device_info JSON")
	}

	ac, err := env.repo.FindActivationCodeByID(ctx, codeID)
	if err != nil {
		t.Fatal(err)
	}
	if ac.Status != model.ActivationCodeStatusUsed || ac.UsedMid == nil || *ac.UsedMid != resp.Mid {
		t.Fatalf("activation code not consumed correctly: %+v", ac)
	}
	if ac.UsedKeyID == nil || *ac.UsedKeyID != resp.KeyID {
		t.Fatal("activation code should record used_key_id")
	}

	if got := env.sequenceValue(t); got != 1 {
		t.Fatalf("sequence = %d, want 1", got)
	}
}

func TestEnrollGlobalSequenceAcrossDeviceTypes(t *testing.T) {
	env := newTestEnv(t)

	first, _, _ := env.enroll(t, model.DeviceTypeMobileCaseMachine)
	second, _, _ := env.enroll(t, model.DeviceTypePuzzleMachine)

	if first.Mid != "SJK600001" {
		t.Fatalf("first mid = %q, want SJK600001", first.Mid)
	}
	if second.Mid != "PTJ600002" {
		t.Fatalf("second mid = %q, want PTJ600002", second.Mid)
	}
}

func TestEnrollRejectsInvalidPublicKey(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	code, codeID := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)

	cases := []string{"!!!not-base64!!!", base64.StdEncoding.EncodeToString([]byte("short"))}
	for _, pub := range cases {
		_, err := env.enrollment.Enroll(ctx, model.EnrollRequest{
			ActivationCode: code, PublicKey: pub, Fingerprint: "fp",
		})
		if !errors.Is(err, ErrInvalidPublicKey) {
			t.Fatalf("Enroll() error = %v, want ErrInvalidPublicKey", err)
		}
	}

	// 非法公钥不得产生任何写入
	ac, err := env.repo.FindActivationCodeByID(ctx, codeID)
	if err != nil {
		t.Fatal(err)
	}
	if ac.Status != model.ActivationCodeStatusPending {
		t.Fatal("activation code must stay pending when public key is invalid")
	}
	var deviceCount int64
	if err := env.db.Model(&model.DeviceInsert{}).Count(&deviceCount).Error; err != nil {
		t.Fatal(err)
	}
	if deviceCount != 0 {
		t.Fatalf("device count = %d, want 0", deviceCount)
	}
}

func TestEnrollRejectsUnavailableActivationCodes(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	enroll := func(code string) error {
		_, err := env.enrollment.Enroll(ctx, model.EnrollRequest{
			ActivationCode: code, PublicKey: pubB64, Fingerprint: "fp",
		})
		return err
	}

	// 不存在
	if err := enroll("NOT-A-REAL-CODE"); !errors.Is(err, ErrActivationCodeInvalid) {
		t.Fatalf("unknown code error = %v, want ErrActivationCodeInvalid", err)
	}

	// 已过期
	expiredCode, expiredID := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
	if err := env.db.Model(&model.ActivationCode{}).Where("id = ?", expiredID).
		Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := enroll(expiredCode); !errors.Is(err, ErrActivationCodeInvalid) {
		t.Fatalf("expired code error = %v, want ErrActivationCodeInvalid", err)
	}

	// 已撤销
	revokedCode, revokedID := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
	if _, err := env.activation.Revoke(ctx, revokedID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := enroll(revokedCode); !errors.Is(err, ErrActivationCodeInvalid) {
		t.Fatalf("revoked code error = %v, want ErrActivationCodeInvalid", err)
	}

	// 已使用
	usedCode, _ := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
	if err := enroll(usedCode); err != nil {
		t.Fatalf("first use should succeed: %v", err)
	}
	if err := enroll(usedCode); !errors.Is(err, ErrActivationCodeInvalid) {
		t.Fatalf("reuse error = %v, want ErrActivationCodeInvalid", err)
	}
}

func TestEnrollPreboundDevice(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.createDevice(t, "SJK609001", model.DeviceTypeMobileCaseMachine, model.DeviceStatusActive)
	mid := "SJK609001"
	code, _ := env.issueCode(t, model.DeviceTypeMobileCaseMachine, &mid)

	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	resp, err := env.enrollment.Enroll(ctx, model.EnrollRequest{
		ActivationCode: code,
		PublicKey:      base64.StdEncoding.EncodeToString(pub),
		Fingerprint:    "fp-prebound",
	})
	if err != nil {
		t.Fatalf("Enroll() error = %v", err)
	}
	if resp.Mid != mid {
		t.Fatalf("mid = %q, want %q", resp.Mid, mid)
	}

	// 预绑定不消耗全局序号
	if got := env.sequenceValue(t); got != 0 {
		t.Fatalf("sequence = %d, want 0 for prebound enrollment", got)
	}

	// 同一设备已有有效凭证时，新的预绑定激活码必须失败
	another, _ := env.issueCode(t, model.DeviceTypeMobileCaseMachine, &mid)
	pub2, _, _ := ed25519.GenerateKey(rand.Reader)
	_, err = env.enrollment.Enroll(ctx, model.EnrollRequest{
		ActivationCode: another,
		PublicKey:      base64.StdEncoding.EncodeToString(pub2),
		Fingerprint:    "fp-prebound-2",
	})
	if !errors.Is(err, ErrPreboundDeviceUnavailable) {
		t.Fatalf("Enroll() error = %v, want ErrPreboundDeviceUnavailable", err)
	}
}

func TestEnrollPreboundDeviceTypeMismatch(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	// 设备类型是拼图机，但激活码是手机壳机
	env.createDevice(t, "PTJ609001", model.DeviceTypePuzzleMachine, model.DeviceStatusActive)
	mid := "PTJ609001"

	if _, err := env.activation.Generate(ctx, model.GenerateActivationCodesRequest{
		DeviceType: model.DeviceTypeMobileCaseMachine,
		Quantity:   1,
		ExpiresAt:  time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
		Mid:        &mid,
	}, nil); !errors.Is(err, ErrPreboundDeviceUnavailable) {
		t.Fatalf("Generate() error = %v, want ErrPreboundDeviceUnavailable", err)
	}

	// 绕过管理端直接插入预绑定错配的激活码，注册时仍必须失败
	plain, err := crypto.GenerateActivationCode()
	if err != nil {
		t.Fatal(err)
	}
	raw := &model.ActivationCode{
		CodeHash:   crypto.HashActivationCode(plain),
		DeviceType: model.DeviceTypeMobileCaseMachine,
		Mid:        &mid,
		Status:     model.ActivationCodeStatusPending,
		ExpiresAt:  time.Now().Add(time.Hour),
	}
	if err := env.repo.CreateActivationCodes(ctx, []*model.ActivationCode{raw}); err != nil {
		t.Fatal(err)
	}

	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	_, err = env.enrollment.Enroll(ctx, model.EnrollRequest{
		ActivationCode: plain,
		PublicKey:      base64.StdEncoding.EncodeToString(pub),
		Fingerprint:    "fp",
	})
	if !errors.Is(err, ErrPreboundDeviceUnavailable) {
		t.Fatalf("Enroll() error = %v, want ErrPreboundDeviceUnavailable", err)
	}
}

func TestEnrollRejectsWhenSequenceExhausted(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	if err := env.db.Model(&model.MidSequence{}).Where("id = ?", 1).
		Update("current_value", repository.MaxMIDSequence).Error; err != nil {
		t.Fatal(err)
	}

	code, codeID := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	_, err := env.enrollment.Enroll(ctx, model.EnrollRequest{
		ActivationCode: code,
		PublicKey:      base64.StdEncoding.EncodeToString(pub),
		Fingerprint:    "fp",
	})
	if !errors.Is(err, ErrMIDSequenceExhausted) {
		t.Fatalf("Enroll() error = %v, want ErrMIDSequenceExhausted", err)
	}

	ac, err := env.repo.FindActivationCodeByID(ctx, codeID)
	if err != nil {
		t.Fatal(err)
	}
	if ac.Status != model.ActivationCodeStatusPending {
		t.Fatal("activation code must remain pending after rollback")
	}
}

func TestEnrollConcurrentSameActivationCode(t *testing.T) {
	env := newTestEnv(t)
	code, _ := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	const workers = 5
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		success int
		errs    []error
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := env.enrollment.Enroll(context.Background(), model.EnrollRequest{
				ActivationCode: code, PublicKey: pubB64, Fingerprint: "fp",
			})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				success++
			} else {
				errs = append(errs, err)
			}
		}()
	}
	wg.Wait()

	if success != 1 {
		t.Fatalf("success = %d, want exactly 1 (errs=%v)", success, errs)
	}
	for _, err := range errs {
		if !errors.Is(err, ErrActivationCodeInvalid) {
			t.Fatalf("unexpected concurrent error: %v", err)
		}
	}
}

func TestEnrollConcurrentMIDUnique(t *testing.T) {
	env := newTestEnv(t)
	const workers = 10

	midSet := make(map[string]struct{}, workers)
	mu := sync.Mutex{}
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		code, _ := env.issueCode(t, model.DeviceTypeMobileCaseMachine, nil)
		pub, _, _ := ed25519.GenerateKey(rand.Reader)
		pubB64 := base64.StdEncoding.EncodeToString(pub)

		wg.Add(1)
		go func(code string) {
			defer wg.Done()
			resp, err := env.enrollment.Enroll(context.Background(), model.EnrollRequest{
				ActivationCode: code, PublicKey: pubB64, Fingerprint: "fp",
			})
			if err != nil {
				t.Errorf("Enroll() error = %v", err)
				return
			}
			mu.Lock()
			midSet[resp.Mid] = struct{}{}
			mu.Unlock()
		}(code)
	}
	wg.Wait()

	if len(midSet) != workers {
		t.Fatalf("unique mids = %d, want %d", len(midSet), workers)
	}
	if got := env.sequenceValue(t); got != workers {
		t.Fatalf("sequence = %d, want %d", got, workers)
	}
}

func TestChallengeAndVerifySuccess(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	enrolled, priv, _ := env.enroll(t, model.DeviceTypeMobileCaseMachine)

	challenge, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID,
	})
	if err != nil {
		t.Fatalf("CreateChallenge() error = %v", err)
	}
	if challenge.ExpiresIn != int64(testChallengeTTL.Seconds()) || challenge.Algorithm != "Ed25519" {
		t.Fatalf("unexpected challenge: %+v", challenge)
	}
	if challenge.Nonce == "" {
		t.Fatal("nonce should not be empty")
	}

	payload := crypto.BuildAuthPayload(enrolled.Mid, enrolled.KeyID, challenge.Nonce)
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))

	pair, err := env.authSvc.VerifyChallenge(ctx, model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Nonce: challenge.Nonce, Signature: signature,
	})
	if err != nil {
		t.Fatalf("VerifyChallenge() error = %v", err)
	}
	if pair.TokenType != "Bearer" || pair.ExpiresIn != int64(testTokenTTL.Seconds()) {
		t.Fatalf("unexpected token pair: %+v", pair)
	}

	p, err := env.jwt.Verify(pair.AccessToken, auth.AudienceDevice)
	if err != nil {
		t.Fatalf("Verify(device token) error = %v", err)
	}
	if p.Type != "device" || p.Mid != enrolled.Mid || p.KeyID != enrolled.KeyID {
		t.Fatalf("unexpected principal: %+v", p)
	}
	if _, err := strconv.ParseUint(p.ID, 10, 64); err != nil {
		t.Fatalf("sub must stay numeric device id, got %q", p.ID)
	}
	if _, err := env.jwt.Verify(pair.AccessToken, auth.AudiencePlatform); !errors.Is(err, auth.ErrAudienceMismatch) {
		t.Fatalf("device token used on platform audience error = %v, want ErrAudienceMismatch", err)
	}

	platformToken, err := env.jwt.SignAccess(auth.Principal{ID: "1", Type: "user", Audience: auth.AudiencePlatform})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.jwt.Verify(platformToken, auth.AudienceDevice); !errors.Is(err, auth.ErrAudienceMismatch) {
		t.Fatalf("platform token used on device audience error = %v, want ErrAudienceMismatch", err)
	}
}

func TestVerifyWrongSignatureKeepsChallenge(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	enrolled, priv, _ := env.enroll(t, model.DeviceTypeMobileCaseMachine)

	challenge, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{Mid: enrolled.Mid, KeyID: enrolled.KeyID})
	if err != nil {
		t.Fatal(err)
	}

	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	payload := crypto.BuildAuthPayload(enrolled.Mid, enrolled.KeyID, challenge.Nonce)
	wrongSig := base64.StdEncoding.EncodeToString(ed25519.Sign(otherPriv, payload))

	if _, err := env.authSvc.VerifyChallenge(ctx, model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Nonce: challenge.Nonce, Signature: wrongSig,
	}); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("VerifyChallenge() error = %v, want ErrAuthFailed", err)
	}

	// 错误签名不得消费 Challenge：用正确签名仍可成功
	if _, err := env.authSvc.VerifyChallenge(ctx, model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Nonce: challenge.Nonce,
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload)),
	}); err != nil {
		t.Fatalf("VerifyChallenge() after wrong signature error = %v", err)
	}
}

func TestVerifyChallengeReplayRejected(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	enrolled, priv, _ := env.enroll(t, model.DeviceTypeMobileCaseMachine)

	challenge, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{Mid: enrolled.Mid, KeyID: enrolled.KeyID})
	if err != nil {
		t.Fatal(err)
	}
	req := model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Nonce: challenge.Nonce,
		Signature: sign(t, priv, enrolled.Mid, enrolled.KeyID, challenge.Nonce),
	}

	if _, err := env.authSvc.VerifyChallenge(ctx, req); err != nil {
		t.Fatalf("first verify error = %v", err)
	}
	if _, err := env.authSvc.VerifyChallenge(ctx, req); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("replay error = %v, want ErrAuthFailed", err)
	}
}

func TestVerifyChallengeBindingMismatch(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	enrolled, priv, _ := env.enroll(t, model.DeviceTypeMobileCaseMachine)

	// 给同一台设备再挂一个 key，用于制造 key_id 与 Challenge 绑定不一致
	pub2, priv2, _ := ed25519.GenerateKey(rand.Reader)
	secondKey := &model.Credential{
		Mid: enrolled.Mid, KeyID: "key-2", Algorithm: "Ed25519",
		PublicKey: base64.StdEncoding.EncodeToString(pub2), Status: model.CredentialStatusActive,
	}
	if err := env.repo.CreateCredential(ctx, secondKey); err != nil {
		t.Fatal(err)
	}

	challenge, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{Mid: enrolled.Mid, KeyID: enrolled.KeyID})
	if err != nil {
		t.Fatal(err)
	}

	// 用 key-2 对绑定到 enrolled.KeyID 的 nonce 签名
	sig := sign(t, priv2, enrolled.Mid, "key-2", challenge.Nonce)
	if _, err := env.authSvc.VerifyChallenge(ctx, model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: "key-2", Nonce: challenge.Nonce, Signature: sig,
	}); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("binding mismatch error = %v, want ErrAuthFailed", err)
	}

	// Challenge 未被消费，正确绑定仍可通过
	if _, err := env.authSvc.VerifyChallenge(ctx, model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Nonce: challenge.Nonce,
		Signature: sign(t, priv, enrolled.Mid, enrolled.KeyID, challenge.Nonce),
	}); err != nil {
		t.Fatalf("correct binding error = %v", err)
	}
}

func TestChallengeRejectsUnavailableDevices(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	enrolled, _, _ := env.enroll(t, model.DeviceTypeMobileCaseMachine)

	// 凭证被吊销
	if err := env.credential.RevokeCredential(ctx, enrolled.Mid, enrolled.KeyID); err != nil {
		t.Fatalf("revoke credential: %v", err)
	}
	if _, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID,
	}); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("revoked credential error = %v, want ErrAuthFailed", err)
	}

	// 设备被禁用
	if err := env.credential.DisableDevice(ctx, enrolled.Mid); err != nil {
		t.Fatalf("disable device: %v", err)
	}
	if _, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID,
	}); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("disabled device error = %v, want ErrAuthFailed", err)
	}
}

func TestChallengeFailsClosedWithoutRedis(t *testing.T) {
	env := newTestEnvWithRedis(t, false)
	ctx := context.Background()

	enrolled := model.EnrollResponse{Mid: "SJK600001", KeyID: "key-1"}
	// 直接造数据，避免依赖注册链路
	env.createDevice(t, enrolled.Mid, model.DeviceTypeMobileCaseMachine, model.DeviceStatusActive)
	if err := env.repo.CreateCredential(ctx, &model.Credential{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Algorithm: "Ed25519",
		PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32)), Status: model.CredentialStatusActive,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := env.authSvc.CreateChallenge(ctx, model.ChallengeRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID,
	}); !errors.Is(err, ErrChallengeStoreUnavailable) {
		t.Fatalf("CreateChallenge() error = %v, want ErrChallengeStoreUnavailable", err)
	}
	if _, err := env.authSvc.VerifyChallenge(ctx, model.VerifyRequest{
		Mid: enrolled.Mid, KeyID: enrolled.KeyID, Nonce: "n", Signature: "s",
	}); !errors.Is(err, ErrChallengeStoreUnavailable) {
		t.Fatalf("VerifyChallenge() error = %v, want ErrChallengeStoreUnavailable", err)
	}
}

func TestActivationCodePlaintextPersisted(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	resp, err := env.activation.Generate(ctx, model.GenerateActivationCodesRequest{
		DeviceType: model.DeviceTypePuzzleMachine,
		Quantity:   3,
		ExpiresAt:  time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
	}, nil)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if len(resp.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(resp.Items))
	}
	want := make(map[uint64]string, len(resp.Items))
	for _, item := range resp.Items {
		if len(item.ActivationCode) != 32 {
			t.Fatalf("activation code = %q, want 32 chars", item.ActivationCode)
		}
		want[item.ID] = item.ActivationCode
	}

	list, err := env.activation.List(ctx, model.ListActivationCodesQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	matched := 0
	for _, item := range list.Items {
		code, ok := want[item.ID]
		if !ok {
			continue
		}
		matched++
		if item.ActivationCode != code {
			t.Fatalf("list item %d activation code = %q, want %q", item.ID, item.ActivationCode, code)
		}
	}
	if matched != len(want) {
		t.Fatalf("list matched %d activation codes, want %d", matched, len(want))
	}

	first := resp.Items[0]
	detail, err := env.activation.Get(ctx, first.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if detail.ActivationCode != first.ActivationCode {
		t.Fatalf("detail activation code = %q, want %q", detail.ActivationCode, first.ActivationCode)
	}
}

func TestActivationCodeGenerateValidation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	if _, err := env.activation.Generate(ctx, model.GenerateActivationCodesRequest{
		DeviceType: model.DeviceTypeMobileCaseMachine, Quantity: 0,
		ExpiresAt: time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
	}, nil); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("quantity error = %v", err)
	}

	if _, err := env.activation.Generate(ctx, model.GenerateActivationCodesRequest{
		DeviceType: "unknown_type", Quantity: 1,
		ExpiresAt: time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
	}, nil); !errors.Is(err, ErrDeviceTypeNotFound) {
		t.Fatalf("device type error = %v", err)
	}

	if _, err := env.activation.Generate(ctx, model.GenerateActivationCodesRequest{
		DeviceType: model.DeviceTypeMobileCaseMachine, Quantity: 1, ExpiresAt: "not-a-date",
	}, nil); !errors.Is(err, ErrInvalidExpiresAt) {
		t.Fatalf("expires_at error = %v", err)
	}

	if _, err := env.activation.Generate(ctx, model.GenerateActivationCodesRequest{
		DeviceType: model.DeviceTypeMobileCaseMachine, Quantity: 1,
		ExpiresAt: time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05"),
	}, nil); !errors.Is(err, ErrInvalidExpiresAt) {
		t.Fatalf("past expires_at error = %v", err)
	}
}

func TestCredentialServiceDeviceGovernance(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	enrolled, _, _ := env.enroll(t, model.DeviceTypePuzzleMachine)

	creds, err := env.credential.ListCredentials(ctx, enrolled.Mid)
	if err != nil || len(creds) != 1 {
		t.Fatalf("ListCredentials() len = %d, err = %v", len(creds), err)
	}

	// 不存在的设备
	if _, err := env.credential.ListCredentials(ctx, "PTJ609999"); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("ListCredentials() missing error = %v", err)
	}

	// 不属于该 MID 的 key
	if err := env.credential.RevokeCredential(ctx, enrolled.Mid, "unknown-key"); !errors.Is(err, ErrCredentialNotFound) {
		t.Fatalf("RevokeCredential() unknown key error = %v", err)
	}

	// 吊销后仍保留历史
	if err := env.credential.RevokeCredential(ctx, enrolled.Mid, enrolled.KeyID); err != nil {
		t.Fatalf("RevokeCredential() error = %v", err)
	}
	creds, err = env.credential.ListCredentials(ctx, enrolled.Mid)
	if err != nil || len(creds) != 1 || creds[0].Status != model.CredentialStatusRevoked {
		t.Fatalf("credentials after revoke = %+v, err = %v", creds, err)
	}
	// 幂等
	if err := env.credential.RevokeCredential(ctx, enrolled.Mid, enrolled.KeyID); err != nil {
		t.Fatalf("idempotent revoke error = %v", err)
	}

	fps, err := env.credential.ListFingerprints(ctx, enrolled.Mid)
	if err != nil || len(fps) != 1 {
		t.Fatalf("ListFingerprints() len = %d, err = %v", len(fps), err)
	}

	if err := env.credential.DisableDevice(ctx, enrolled.Mid); err != nil {
		t.Fatalf("DisableDevice() error = %v", err)
	}
	device, _ := env.repo.FindDeviceByMid(ctx, enrolled.Mid)
	if device.Status != model.DeviceStatusDisabled {
		t.Fatalf("status = %q, want disabled", device.Status)
	}
	if err := env.credential.EnableDevice(ctx, enrolled.Mid); err != nil {
		t.Fatalf("EnableDevice() error = %v", err)
	}
	device, _ = env.repo.FindDeviceByMid(ctx, enrolled.Mid)
	if device.Status != model.DeviceStatusActive {
		t.Fatalf("status = %q, want active", device.Status)
	}

	if err := env.credential.DisableDevice(ctx, "PTJ609999"); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("DisableDevice() missing error = %v", err)
	}
}
