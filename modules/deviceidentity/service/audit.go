package service

import "go.uber.org/zap"

// 审计事件名（结构化 zap 日志代替审计表，项目当前无审计表）。
const (
	auditActivationCodeGenerate = "device_activation_code.generate"
	auditActivationCodeRevoke   = "device_activation_code.revoke"
	auditDeviceEnroll           = "device.enroll"
	auditCredentialRevoke       = "device_credential.revoke"
	auditDeviceDisable          = "device.disable"
	auditDeviceEnable           = "device.enable"
)

// audit 输出一条结构化审计日志。
// 不记录明文激活码、私钥、完整 JWT 等敏感材料。
func audit(log *zap.Logger, action string, fields ...zap.Field) {
	if log == nil {
		return
	}
	all := make([]zap.Field, 0, len(fields)+1)
	all = append(all, zap.String("audit_action", action))
	all = append(all, fields...)
	log.Info("device identity audit", all...)
}
