package service

import (
	"dms-server-api/modules/deviceidentity/crypto"
	"dms-server-api/modules/deviceidentity/model"
)

// KeyPairService 提供测试用的密钥对生成与签名能力。
//
// 仅用于联调测试：不落库、不写缓存、不产生任何副作用。
type KeyPairService struct{}

// NewKeyPairService 通过构造函数创建 Service（无外部依赖）。
func NewKeyPairService() *KeyPairService {
	return &KeyPairService{}
}

// Generate 生成一对 Ed25519 密钥，公钥使用与 /enroll 一致的 Base64 规范编码。
func (s *KeyPairService) Generate() (*model.GenerateKeyPairResponse, error) {
	pub, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		return nil, err
	}
	return &model.GenerateKeyPairResponse{
		Algorithm:  "Ed25519",
		PublicKey:  crypto.EncodePublicKey(pub),
		PrivateKey: crypto.EncodePrivateKey(priv),
	}, nil
}

// Sign 使用请求上传的私钥，对 /auth/verify 所需的签名内容签名。
//
// 签名内容与设备端一致：DMS-DEVICE-AUTH-V1\n{mid}\n{key_id}\n{nonce}。
// 私钥只参与本次计算，不落库、不写日志。
func (s *KeyPairService) Sign(req model.SignRequest) (*model.SignResponse, error) {
	priv, err := crypto.ParsePrivateKey(req.PrivateKey)
	if err != nil {
		return nil, ErrInvalidPrivateKey
	}
	payload := crypto.BuildAuthPayload(req.Mid, req.KeyID, req.Nonce)
	return &model.SignResponse{Signature: crypto.SignPayload(priv, payload)}, nil
}
