package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"dms-server-api/modules/integration/model"
	"dms-server-api/modules/integration/repository"
)

// callbackFixture 是回调链路的最小数据集：厂商、账号、映射、已下发命令各一条。
type callbackFixture struct {
	svc      *Service
	db       *gorm.DB
	account  *model.Account
	mapping  *model.DeviceMapping
	command  *model.DeviceCommand
	deviceID uint64
}

const (
	fixtureMachineNum = "M-1"
	fixtureRequestID  = "req-1"
)

// newCallbackFixture 建 sqlite 内存库并写入夹具数据。
func newCallbackFixture(t *testing.T) *callbackFixture {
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
		&model.Provider{},
		&model.Account{},
		&model.DeviceMapping{},
		&model.CallbackEvent{},
		&model.DeviceCommand{},
		&model.CommandEvent{},
	); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	// 去重唯一键来自 SQL 迁移，AutoMigrate 不会带过来，测试里补建
	if err := db.Exec("CREATE UNIQUE INDEX uk_dedup ON wm_integration_callback_events (provider_id, request_id, action, machine_num)").Error; err != nil {
		t.Fatalf("create unique index: %v", err)
	}

	provider := &model.Provider{
		ProviderCode: model.ProviderCodeCaiyunjuan,
		ProviderName: "彩云卷设备",
		Status:       "active",
	}
	if err := db.Create(provider).Error; err != nil {
		t.Fatalf("create provider: %v", err)
	}

	f := &callbackFixture{
		db: db,
		account: &model.Account{
			ProviderID:      provider.ID,
			MerchantID:      7,
			AccountID:       99,
			AppID:           "app-id",
			AppSecretCipher: "cipher",
			AccountName:     "测试账号",
			Timezone:        8,
			Status:          model.AccountStatusActive,
		},
		deviceID: 10,
	}
	if err := db.Create(f.account).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}

	f.mapping = &model.DeviceMapping{
		AccountID:    f.account.ID,
		DeviceID:     f.deviceID,
		MachineNum:   fixtureMachineNum,
		MachineID:    5,
		OnlineStatus: "online",
	}
	if err := db.Create(f.mapping).Error; err != nil {
		t.Fatalf("create mapping: %v", err)
	}

	f.command = f.createCommand(t, fixtureRequestID, f.deviceID, time.Now())

	f.svc = New(Options{Repo: repository.New(db)})
	return f
}

// createCommand 落一条 dispatched 的出货命令。
func (f *callbackFixture) createCommand(t *testing.T, requestID string, deviceID uint64, createdAt time.Time) *model.DeviceCommand {
	t.Helper()
	cmd := &model.DeviceCommand{
		DeviceID:      deviceID,
		RequestID:     &requestID,
		Action:        model.CommandActionOutput,
		NeedResult:    "yes",
		Status:        model.CommandStatusDispatched,
		RequestParams: []byte(`{}`),
		CreatedAt:     createdAt,
	}
	if err := f.db.Create(cmd).Error; err != nil {
		t.Fatalf("create command: %v", err)
	}
	return cmd
}

// status 读取命令当前状态。
func (f *callbackFixture) status(t *testing.T, id uint64) string {
	t.Helper()
	var cmd model.DeviceCommand
	if err := f.db.First(&cmd, id).Error; err != nil {
		t.Fatalf("load command: %v", err)
	}
	return cmd.Status
}

// event 读取回调事件的处理状态与关联命令。
func (f *callbackFixture) event(t *testing.T, requestID string) model.CallbackEvent {
	t.Helper()
	var ev model.CallbackEvent
	if err := f.db.Where("request_id = ?", requestID).First(&ev).Error; err != nil {
		t.Fatalf("load callback event: %v", err)
	}
	return ev
}

// eventCount 回调事件总数，用于验证重复回调未重复落库。
func (f *callbackFixture) eventCount(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(&model.CallbackEvent{}).Count(&n).Error; err != nil {
		t.Fatalf("count callback events: %v", err)
	}
	return n
}

func TestHandleCallbackMarksCommandSuccess(t *testing.T) {
	f := newCallbackFixture(t)
	ctx := context.Background()

	err := f.svc.HandleCallback(ctx, model.CallbackPayload{
		Action:     CallbackActionOutput,
		RequestID:  fixtureRequestID,
		MachineNum: fixtureMachineNum,
		BoxS:       []byte(`[1,2]`),
		BoxF:       []byte(`[]`),
		Raw:        []byte(`{"action":"putout_r"}`),
	})
	if err != nil {
		t.Fatalf("handle callback: %v", err)
	}

	if got := f.status(t, f.command.ID); got != model.CommandStatusSuccess {
		t.Errorf("command status = %q, want %q", got, model.CommandStatusSuccess)
	}
	ev := f.event(t, fixtureRequestID)
	if ev.ProcessStatus != model.CallbackStatusMatched {
		t.Errorf("callback status = %q, want %q", ev.ProcessStatus, model.CallbackStatusMatched)
	}
	if ev.CommandID != int64(f.command.ID) {
		t.Errorf("callback command_id = %d, want %d", ev.CommandID, f.command.ID)
	}
	if ev.AccountID != f.account.ID {
		t.Errorf("callback account_id = %d, want %d", ev.AccountID, f.account.ID)
	}
}

func TestHandleCallbackWithFailedBoxesMarksFailed(t *testing.T) {
	f := newCallbackFixture(t)

	err := f.svc.HandleCallback(context.Background(), model.CallbackPayload{
		Action:     CallbackActionOutput,
		RequestID:  fixtureRequestID,
		MachineNum: fixtureMachineNum,
		BoxF:       []byte(`[{"box_number":"3","msg":"card jam"}]`),
		Raw:        []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("handle callback: %v", err)
	}

	if got := f.status(t, f.command.ID); got != model.CommandStatusFailed {
		t.Errorf("command status = %q, want %q", got, model.CommandStatusFailed)
	}
}

func TestHandleCallbackDuplicateIsIdempotent(t *testing.T) {
	f := newCallbackFixture(t)
	payload := model.CallbackPayload{
		Action:     CallbackActionOutput,
		RequestID:  fixtureRequestID,
		MachineNum: fixtureMachineNum,
		BoxF:       []byte(`[]`),
		Raw:        []byte(`{}`),
	}

	if err := f.svc.HandleCallback(context.Background(), payload); err != nil {
		t.Fatalf("first callback: %v", err)
	}
	if err := f.svc.HandleCallback(context.Background(), payload); err != nil {
		t.Fatalf("duplicate callback must succeed, got %v", err)
	}

	if n := f.eventCount(t); n != 1 {
		t.Errorf("callback events = %d, want 1", n)
	}
	if got := f.status(t, f.command.ID); got != model.CommandStatusSuccess {
		t.Errorf("command status = %q, want %q", got, model.CommandStatusSuccess)
	}
}

func TestHandleCallbackUnknownRequestIsUnmatched(t *testing.T) {
	f := newCallbackFixture(t)

	err := f.svc.HandleCallback(context.Background(), model.CallbackPayload{
		Action:     CallbackActionOutput,
		RequestID:  "not-exist",
		MachineNum: fixtureMachineNum,
		BoxF:       []byte(`[]`),
		Raw:        []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("unmatched callback must not fail, got %v", err)
	}

	if ev := f.event(t, "not-exist"); ev.ProcessStatus != model.CallbackStatusUnmatched {
		t.Errorf("callback status = %q, want %q", ev.ProcessStatus, model.CallbackStatusUnmatched)
	}
	if got := f.status(t, f.command.ID); got != model.CommandStatusDispatched {
		t.Errorf("command status = %q, want dispatched", got)
	}
}

func TestHandleCallbackDeviceMismatchMarksFailed(t *testing.T) {
	f := newCallbackFixture(t)
	other := f.createCommand(t, "req-2", f.deviceID+100, time.Now())

	err := f.svc.HandleCallback(context.Background(), model.CallbackPayload{
		Action:     CallbackActionOutput,
		RequestID:  "req-2",
		MachineNum: fixtureMachineNum,
		BoxF:       []byte(`[]`),
		Raw:        []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("mismatch callback must not fail, got %v", err)
	}

	if got := f.status(t, other.ID); got != model.CommandStatusFailed {
		t.Errorf("command status = %q, want %q", got, model.CommandStatusFailed)
	}
	if ev := f.event(t, "req-2"); ev.ProcessStatus != model.CallbackStatusError {
		t.Errorf("callback status = %q, want %q", ev.ProcessStatus, model.CallbackStatusError)
	}
}

func TestHandleCallbackIgnoresOtherActions(t *testing.T) {
	f := newCallbackFixture(t)

	err := f.svc.HandleCallback(context.Background(), model.CallbackPayload{
		Action:     "stock_r",
		RequestID:  "req-3",
		MachineNum: fixtureMachineNum,
		Raw:        []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("handle callback: %v", err)
	}

	if ev := f.event(t, "req-3"); ev.ProcessStatus != model.CallbackStatusIgnored {
		t.Errorf("callback status = %q, want %q", ev.ProcessStatus, model.CallbackStatusIgnored)
	}
	if got := f.status(t, f.command.ID); got != model.CommandStatusDispatched {
		t.Errorf("command status = %q, want dispatched", got)
	}
}

func TestHandleCallbackRejectsIncompletePayload(t *testing.T) {
	f := newCallbackFixture(t)

	err := f.svc.HandleCallback(context.Background(), model.CallbackPayload{Action: CallbackActionOutput})
	if !errors.Is(err, ErrInvalidCallback) {
		t.Fatalf("want ErrInvalidCallback, got %v", err)
	}
	if n := f.eventCount(t); n != 0 {
		t.Errorf("callback events = %d, want 0", n)
	}
}

func TestTimeoutCommands(t *testing.T) {
	f := newCallbackFixture(t)
	// 夹具里已有的命令是刚下发的，不应被超时处理
	fresh := f.createCommand(t, "req-fresh", f.deviceID, time.Now())
	stale := f.createCommand(t, "req-stale", f.deviceID, time.Now().Add(-5*time.Minute))

	n, err := f.svc.TimeoutCommands(context.Background())
	if err != nil {
		t.Fatalf("timeout commands: %v", err)
	}
	if n != 1 {
		t.Errorf("handled = %d, want 1", n)
	}
	if got := f.status(t, stale.ID); got != model.CommandStatusTimeout {
		t.Errorf("stale command status = %q, want %q", got, model.CommandStatusTimeout)
	}
	if got := f.status(t, fresh.ID); got != model.CommandStatusDispatched {
		t.Errorf("fresh command status = %q, want dispatched", got)
	}
}
