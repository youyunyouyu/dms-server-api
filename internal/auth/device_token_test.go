package auth

// 设备 JWT Token 生成测试（仅供本地调试使用）。
//
// 运行方式：
//
//	go test ./internal/auth -run TestGenerateDeviceToken -v
//
// 可选参数（-flag 默认值可直接满足大多数测试场景）：
//
//	go test ./internal/auth -run TestGenerateDeviceToken -v \
//	    -mid SJK600001 -sub 1001 -ttl 24h
//
// 生成的 token 与生产服务使用同一套签发逻辑（HS256 + 同一 secret/issuer），
// 因此可直接拿去访问 device-api 端的接口；其它端（platform/merchant/open）
// 不会接受此 token（aud 隔离）。
//
// 注意：本文件为临时调试用途，不要把它当成单元测试依赖任何外部环境，
// 也不要在 CI 中运行（它只是把 token 打印到 stdout）。

import (
	"encoding/json"
	"flag"
	"fmt"
	"testing"
	"time"
)

// devSecretFromConfig 与 configs/config.yaml 中的 jwt.secret 保持一致，
// 这样生成的 token 才能被运行中的 dms-server-api 直接验签通过。
// 若生产环境更换了 secret，请同步修改这里（或改用环境变量注入）。
const devSecretFromConfig = "u45p_0u4-_iNdcJx1NhS4LXQqDd0QC0wDIR8qHQN_yXB6jZCqxmoLoEyLguvXgVBNLCerYdPGkDUwRwgukht-Q"

// 必须在包级（init 阶段）注册自定义 flag：
// testing 框架会在跑测试前执行 flag.Parse()，若在测试函数内部才注册，
// 框架已经解析完毕，-mid 等参数会被判定为"flag provided but not defined"。
var (
	devTokenMid    = flag.String("mid", "SJK600001", "设备 MID（会写入 claims.mid 与 channels 前缀）")
	devTokenSub    = flag.String("sub", "1001", "设备数字 ID（写入 claims.sub，对应数据库 device.id）")
	devTokenTTL    = flag.Duration("ttl", 2*time.Hour, "token 有效期，例如 1h / 24h / 720h")
	devTokenSecret = flag.String("secret", devSecretFromConfig, "JWT 签名密钥（与服务端 jwt.secret 保持一致）")
	devTokenIssuer = flag.String("issuer", "dms-server-api", "JWT 签发者（与服务端 jwt.issuer 保持一致）")
)

func TestGenerateDeviceToken(t *testing.T) {
	mid, sub, ttl, secret, issuer := devTokenMid, devTokenSub, devTokenTTL, devTokenSecret, devTokenIssuer

	mgr := NewManager(*secret, *issuer, *ttl, 7*24*time.Hour)

	infoB, _ := json.Marshal(map[string]string{"mid": *mid})
	claims := DeviceClaims{
		BaseClaims: BaseClaims{Subject: *sub},
		MID:        *mid,
		Info:       infoB,
		Channels:   []string{"$device:" + *mid + ":cmd"},
	}

	token, err := mgr.SignDeviceWithTTL(claims, *ttl)
	if err != nil {
		t.Fatalf("sign device token: %v", err)
	}

	// 自验一次，确保生成的 token 能被同一 Manager 正常解析。
	if _, err := mgr.VerifyDevice(token); err != nil {
		t.Fatalf("self verify: %v", err)
	}

	fmt.Println("============================================================")
	fmt.Println("  Device JWT 已生成（可直接复制使用）")
	fmt.Println("============================================================")
	fmt.Printf("  mid        : %s\n", *mid)
	fmt.Printf("  sub        : %s\n", *sub)
	fmt.Printf("  ttl        : %s\n", ttl.String())
	fmt.Printf("  expires_at : %s\n", time.Now().Add(*ttl).Format(time.RFC3339))
	fmt.Println("------------------------------------------------------------")
	fmt.Printf("  Bearer %s\n", token)
	fmt.Println("============================================================")
}
