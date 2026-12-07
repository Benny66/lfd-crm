package utils

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"base-backend/config"
)

// 理发照片的签名访问（openspec/changes/barber-haircut-record）。
//
// `<img>` 无法携带 JWT，故照片读取接口不挂 JWT 中间件，改为校验「photo_id + 过期时间」的 HMAC 签名。
// 密钥复用 JWT secret，不新增配置项；换对象存储时把这里替换成预签名 URL 生成即可。

// PhotoURLTTL 签名有效期上限（PRD 要求访问链接带时效签名）。
const PhotoURLTTL = 30 * time.Minute

// photoSecret 返回签名密钥。
func photoSecret() []byte {
	return []byte(config.GlobalConfig.JWT.Secret)
}

// signPayload 计算 HMAC-SHA256 十六进制签名。
func signPayload(payload string) string {
	mac := hmac.New(sha256.New, photoSecret())
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignPhotoURL 生成照片的相对访问地址（带 exp 与 sig 查询参数）。
func SignPhotoURL(photoID uint, ttl time.Duration) string {
	if ttl <= 0 || ttl > PhotoURLTTL {
		ttl = PhotoURLTTL
	}
	exp := time.Now().Add(ttl).Unix()
	payload := fmt.Sprintf("%d:%d", photoID, exp)
	return fmt.Sprintf("/api/haircut_photos/%d?exp=%d&sig=%s", photoID, exp, signPayload(payload))
}

// VerifyPhotoSig 校验签名与过期时间。
func VerifyPhotoSig(photoID uint, exp int64, sig string) bool {
	if exp <= 0 || sig == "" {
		return false
	}
	if time.Now().Unix() > exp {
		return false
	}
	payload := fmt.Sprintf("%d:%d", photoID, exp)
	expected := signPayload(payload)
	return hmac.Equal([]byte(expected), []byte(sig))
}

// ParsePhotoExp 解析 exp 查询参数，非法返回 0。
func ParsePhotoExp(raw string) int64 {
	exp, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return exp
}
