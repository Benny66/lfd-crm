// 成员头像的落盘与受控读取。
//
// 分层铁律：本文件只做业务，不引入任何 HTTP 框架。
//
// 与理发记录照片不同，头像 URL 会长期存进 BarberMember.Avatar，不能使用
// 30 分钟过期的照片签名；改用相对路径编码的不可猜令牌，
// 由专用读取路由逐个请求校验。
package services

import (
	"base-backend/database"
	"base-backend/internal/storage"
	"base-backend/models"
	"encoding/base64"
	"errors"
	"io"
	"path"
	"strings"

	"gorm.io/gorm"
)

// 头像相关错误（controller 按此区分业务码 400 / 404）。
var (
	ErrAvatarMemberNotFound = errors.New("成员不存在")
	ErrAvatarMissingFile    = errors.New("请选择要上传的头像")
	ErrAvatarTooLarge       = errors.New("头像不得超过 5MB")
	ErrAvatarType           = errors.New("仅支持 jpg/png/webp 格式的头像")
	ErrAvatarBadToken       = errors.New("头像令牌无效")
	ErrAvatarNotFound       = errors.New("头像不存在")
)

// avatarDir 头像在存储根目录下的固定子目录，令牌校验以此前缀为准。
const avatarDir = "barber_avatar"

// avatarURLPrefix 稳定 URL 前缀，不含任何时效/签名查询参数。
const avatarURLPrefix = "/api/member_avatars/"

// UploadMemberAvatar 校验并落盘一张成员头像，返回可长期读取的稳定 URL。
//
// 顺序是「校验在前、落盘在后」，落盘后仍复核真实字节数，超限则删除已写文件。
// 两段式保存：本函数只落盘并返回 URL，MUST NOT 改写 BarberMember.Avatar。
func UploadMemberAvatar(memberID uint, filename string, size int64, reader io.Reader) (stableURL string, err error) {
	// 文件名完全不参与落盘，仅保留参数以对齐 controller 的 multipart 元数据。
	_ = filename

	var member models.BarberMember
	if err := database.DB.First(&member, memberID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrAvatarMemberNotFound
		}
		return "", err
	}
	if reader == nil || size <= 0 {
		return "", ErrAvatarMissingFile
	}
	if size > models.HaircutPhotoMaxBytes {
		return "", ErrAvatarTooLarge
	}

	mime, body, err := sniffMime(reader)
	if err != nil {
		return "", err
	}
	if !models.IsAllowedHaircutPhotoMime(mime) {
		return "", ErrAvatarType
	}

	store := HaircutStorage()
	relPath, written, err := store.Save(avatarDir, extForMime(mime), body)
	if err != nil {
		return "", err
	}
	if written > models.HaircutPhotoMaxBytes {
		_ = store.Delete(relPath)
		return "", ErrAvatarTooLarge
	}

	token := base64.RawURLEncoding.EncodeToString([]byte(relPath))
	return avatarURLPrefix + token, nil
}

// avatarReadCloser 把嗅探时读走的前缀拼回流中，Close 仍作用于原文件。
type avatarReadCloser struct {
	io.Reader
	closer io.Closer
}

func (r avatarReadCloser) Close() error { return r.closer.Close() }

// validAvatarRelPath 令牌解码后的相对路径 MUST 是 barber_avatar/ 下的单个文件，
// 扩展名与 extForMime 的产出一致，且不含任何穿越成分。
func validAvatarRelPath(relPath string) bool {
	if !strings.HasPrefix(relPath, avatarDir+"/") {
		return false
	}
	if strings.Contains(relPath, "..") || strings.IndexByte(relPath, 0) >= 0 {
		return false
	}
	name := strings.TrimPrefix(relPath, avatarDir+"/")
	if name == "" || strings.ContainsAny(name, "/\\") {
		return false
	}
	switch path.Ext(name) {
	case ".jpg", ".png", ".webp":
		return true
	default:
		return false
	}
}

// GetMemberAvatarFile 按令牌打开头像文件，返回字节流与嗅探出的 Content-Type。
//
// 不挂 JWT、不校验签名、不允许路径穿越；调用方负责 Close。
func GetMemberAvatarFile(token string) (io.ReadCloser, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, "", ErrAvatarBadToken
	}
	relPath := string(raw)
	if !validAvatarRelPath(relPath) {
		return nil, "", ErrAvatarBadToken
	}

	f, err := HaircutStorage().Open(relPath)
	if err != nil {
		if errors.Is(err, storage.ErrFileAbsent) || errors.Is(err, storage.ErrBadPath) {
			return nil, "", ErrAvatarNotFound
		}
		return nil, "", err
	}
	mime, body, err := sniffMime(f)
	if err != nil {
		_ = f.Close()
		return nil, "", err
	}
	return avatarReadCloser{Reader: body, closer: f}, mime, nil
}
