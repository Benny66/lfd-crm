package services

import (
	"base-backend/database"
	"base-backend/internal/storage"
	"base-backend/models"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 最小图片字节：足够被 sniffMime（http.DetectContentType + RIFF/WEBP 兜底）识别。
var (
	avatarPNGBytes  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0x0D, 'I', 'H', 'D', 'R'}
	avatarJPEGBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0}
	avatarWEBPBytes = []byte("RIFF\x20\x00\x00\x00WEBPVP8 \x10\x00\x00\x00\x10\x00\x00\x00")
)

// useTempAvatarStorage 把头像存储指向临时目录（沿用照片测试范式）。
// 先触发 sync.Once 再赋值，避免首次 HaircutStorage() 把临时 store 覆盖回 ./uploads。
func useTempAvatarStorage(t *testing.T) string {
	t.Helper()
	_ = HaircutStorage()
	prev := storeInst
	dir := t.TempDir()
	storeInst = storage.NewLocalStore(dir)
	t.Cleanup(func() { storeInst = prev })
	return dir
}

func mustAvatarMember(t *testing.T, phone string) *models.BarberMember {
	t.Helper()
	_, member := mustCreateAccount(t, phone, "头像测试")
	return member
}

func avatarFileCount(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, avatarDir))
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("读取头像目录失败: %v", err)
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

func avatarTokenOf(t *testing.T, stableURL string) string {
	t.Helper()
	if !strings.HasPrefix(stableURL, avatarURLPrefix) {
		t.Fatalf("稳定 URL 应以 %s 开头，实际 %q", avatarURLPrefix, stableURL)
	}
	return strings.TrimPrefix(stableURL, avatarURLPrefix)
}

// Test_MemberAvatarUpload_ReturnsStableURL 合法 PNG/JPEG/WEBP 返回稳定 URL 且落盘。
func Test_MemberAvatarUpload_ReturnsStableURL(t *testing.T) {
	setupBarberTestDB(t)
	dir := useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000001")

	cases := []struct {
		name, filename, ext, mime string
		data                      []byte
	}{
		{"png", "a.png", ".png", models.MimePNG, avatarPNGBytes},
		{"jpeg", "a.jpg", ".jpg", models.MimeJPEG, avatarJPEGBytes},
		{"webp", "a.webp", ".webp", models.MimeWEBP, avatarWEBPBytes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stableURL, err := UploadMemberAvatar(member.ID, tc.filename, int64(len(tc.data)), bytes.NewReader(tc.data))
			if err != nil {
				t.Fatalf("上传 %s 失败: %v", tc.name, err)
			}
			token := avatarTokenOf(t, stableURL)
			raw, err := base64.RawURLEncoding.DecodeString(token)
			if err != nil {
				t.Fatalf("令牌应可 RawURL 解码: %v", err)
			}
			rel := string(raw)
			if !strings.HasPrefix(rel, avatarDir+"/") || filepath.Ext(rel) != tc.ext {
				t.Fatalf("解码路径应为 %s/xxx%s，实际 %q", avatarDir, tc.ext, rel)
			}
			stored, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("文件应已落盘: %v", err)
			}
			if !bytes.Equal(stored, tc.data) {
				t.Fatal("落盘字节与上传内容不一致")
			}
			r, mime, err := GetMemberAvatarFile(token)
			if err != nil {
				t.Fatalf("URL 应立即可读: %v", err)
			}
			defer r.Close()
			if mime != tc.mime {
				t.Fatalf("Content-Type 应为 %s，实际 %s", tc.mime, mime)
			}
		})
	}
}

// Test_MemberAvatarUpload_RejectsFakeMime 伪造扩展名/非白名单真实类型被拒且不落盘。
func Test_MemberAvatarUpload_RejectsFakeMime(t *testing.T) {
	setupBarberTestDB(t)
	dir := useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000002")

	for _, tc := range []struct {
		name, filename string
		data           []byte
	}{
		{"pdf-disguised-as-png", "avatar.png", []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")},
		{"plain-text", "avatar.jpg", []byte("this is definitely not an image file")},
		{"gif", "avatar.webp", []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := UploadMemberAvatar(member.ID, tc.filename, int64(len(tc.data)), bytes.NewReader(tc.data)); !errors.Is(err, ErrAvatarType) {
				t.Fatalf("应返回 ErrAvatarType，实际 %v", err)
			}
		})
	}
	if n := avatarFileCount(t, dir); n != 0 {
		t.Fatalf("非法文件不应落盘，实际残留 %d 个", n)
	}
	var after models.BarberMember
	if err := database.DB.First(&after, member.ID).Error; err != nil {
		t.Fatalf("回读成员失败: %v", err)
	}
	if after.Avatar != "" {
		t.Fatalf("上传不应写库，Avatar 实际为 %q", after.Avatar)
	}
}

// Test_MemberAvatarUpload_RejectsOversize 声明超限与真实字节超限都被拒且不残留文件。
func Test_MemberAvatarUpload_RejectsOversize(t *testing.T) {
	setupBarberTestDB(t)
	dir := useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000003")

	if _, err := UploadMemberAvatar(member.ID, "big.png", models.HaircutPhotoMaxBytes+1, bytes.NewReader(avatarPNGBytes)); !errors.Is(err, ErrAvatarTooLarge) {
		t.Fatalf("声明超限应返回 ErrAvatarTooLarge，实际 %v", err)
	}
	if n := avatarFileCount(t, dir); n != 0 {
		t.Fatalf("落盘前拒绝不应留下文件，实际 %d 个", n)
	}

	// 声明合法但真实字节超 5MB：落盘后复核必须删除已写文件。
	huge := make([]byte, 0, int(models.HaircutPhotoMaxBytes)+len(avatarPNGBytes)+1)
	huge = append(huge, avatarPNGBytes...)
	huge = append(huge, bytes.Repeat([]byte("x"), int(models.HaircutPhotoMaxBytes)+1)...)
	if _, err := UploadMemberAvatar(member.ID, "big.png", int64(len(avatarPNGBytes)), bytes.NewReader(huge)); !errors.Is(err, ErrAvatarTooLarge) {
		t.Fatalf("真实字节超限应返回 ErrAvatarTooLarge，实际 %v", err)
	}
	if n := avatarFileCount(t, dir); n != 0 {
		t.Fatalf("落盘后复核超限应删文件，实际残留 %d 个", n)
	}
}

// Test_MemberAvatarUpload_RejectsMissingFileAndUnknownMember 缺文件与目标成员不存在分别拒绝。
func Test_MemberAvatarUpload_RejectsMissingFileAndUnknownMember(t *testing.T) {
	setupBarberTestDB(t)
	dir := useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000004")

	_, err := UploadMemberAvatar(member.ID, "a.png", 0, nil)
	if !errors.Is(err, ErrAvatarMissingFile) || errors.Is(err, ErrAvatarMemberNotFound) {
		t.Fatalf("缺文件应返回 ErrAvatarMissingFile，实际 %v", err)
	}
	_, err = UploadMemberAvatar(999999, "a.png", int64(len(avatarPNGBytes)), bytes.NewReader(avatarPNGBytes))
	if !errors.Is(err, ErrAvatarMemberNotFound) || errors.Is(err, ErrAvatarMissingFile) {
		t.Fatalf("成员不存在应返回 ErrAvatarMemberNotFound，实际 %v", err)
	}
	if n := avatarFileCount(t, dir); n != 0 {
		t.Fatalf("两类失败都不应落盘，实际 %d 个", n)
	}
}

// Test_GetMemberAvatarFile_ReturnsBytes 有效令牌回读图片字节与嗅探 Content-Type。
func Test_GetMemberAvatarFile_ReturnsBytes(t *testing.T) {
	setupBarberTestDB(t)
	useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000005")

	stableURL, err := UploadMemberAvatar(member.ID, "a.png", int64(len(avatarPNGBytes)), bytes.NewReader(avatarPNGBytes))
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	r, mime, err := GetMemberAvatarFile(avatarTokenOf(t, stableURL))
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	defer r.Close()
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("读取字节失败: %v", err)
	}
	if !bytes.Equal(got, avatarPNGBytes) {
		t.Fatal("回读字节与上传内容不一致")
	}
	if mime != models.MimePNG {
		t.Fatalf("Content-Type 应为 image/png，实际 %s", mime)
	}

	// WEBP 必须走 RIFF 兜底嗅探，不能因为声明扩展名而误判。
	webpURL, err := UploadMemberAvatar(member.ID, "a.webp", int64(len(avatarWEBPBytes)), bytes.NewReader(avatarWEBPBytes))
	if err != nil {
		t.Fatalf("上传 webp 失败: %v", err)
	}
	r2, mime2, err := GetMemberAvatarFile(avatarTokenOf(t, webpURL))
	if err != nil {
		t.Fatalf("读取 webp 失败: %v", err)
	}
	defer r2.Close()
	if mime2 != models.MimeWEBP {
		t.Fatalf("webp Content-Type 应为 image/webp，实际 %s", mime2)
	}
}

// Test_GetMemberAvatarFile_RejectsInvalidToken 无效/穿越/越界扩展名/不存在文件都被拒。
func Test_GetMemberAvatarFile_RejectsInvalidToken(t *testing.T) {
	setupBarberTestDB(t)
	useTempAvatarStorage(t)

	encoded := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for _, tc := range []struct {
		name, token string
		want        error
	}{
		{"bad-base64", "!!!", ErrAvatarBadToken},
		{"outside-dir", encoded("barber_haircut/a.png"), ErrAvatarBadToken},
		{"traversal", encoded("barber_avatar/../secret.png"), ErrAvatarBadToken},
		{"absolute", encoded("/tmp/secret.png"), ErrAvatarBadToken},
		{"bad-ext", encoded("barber_avatar/a.gif"), ErrAvatarBadToken},
		{"nested", encoded("barber_avatar/sub/a.png"), ErrAvatarBadToken},
		{"empty-name", encoded("barber_avatar/"), ErrAvatarBadToken},
		{"absent-file", encoded("barber_avatar/deadbeef00.png"), ErrAvatarNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _, err := GetMemberAvatarFile(tc.token)
			if !errors.Is(err, tc.want) {
				t.Fatalf("期望 %v，实际 %v", tc.want, err)
			}
			if r != nil {
				_ = r.Close()
				t.Fatal("失败时不应返回文件流")
			}
		})
	}
}

// Test_MemberAvatarURL_NoExpiryParams URL 不带 exp/sig，长度 ≤255 且可反复读取。
func Test_MemberAvatarURL_NoExpiryParams(t *testing.T) {
	setupBarberTestDB(t)
	useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000007")

	stableURL, err := UploadMemberAvatar(member.ID, "a.png", int64(len(avatarPNGBytes)), bytes.NewReader(avatarPNGBytes))
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	parsed, err := url.Parse(stableURL)
	if err != nil {
		t.Fatalf("URL 解析失败: %v", err)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || strings.Contains(stableURL, "?") || strings.Contains(stableURL, "=") {
		t.Fatalf("稳定 URL 不得带 exp/sig 等参数，实际 %q", stableURL)
	}
	if len(stableURL) > 255 {
		t.Fatalf("URL 长度 %d 超过 Avatar 字段的 255 上限", len(stableURL))
	}
	for i := 0; i < 2; i++ {
		r, _, err := GetMemberAvatarFile(avatarTokenOf(t, stableURL))
		if err != nil {
			t.Fatalf("第 %d 次回读失败: %v", i+1, err)
		}
		_ = r.Close()
	}
}

// Test_MemberAvatarUpload_DoesNotWriteDB 上传只落盘，不改写成员 Avatar。
func Test_MemberAvatarUpload_DoesNotWriteDB(t *testing.T) {
	setupBarberTestDB(t)
	useTempAvatarStorage(t)
	member := mustAvatarMember(t, "13900000008")
	const old = "https://old.example.com/avatar.png"
	if err := database.DB.Model(&models.BarberMember{}).Where("id = ?", member.ID).Update("avatar", old).Error; err != nil {
		t.Fatalf("预置旧头像失败: %v", err)
	}

	if _, err := UploadMemberAvatar(member.ID, "a.png", int64(len(avatarPNGBytes)), bytes.NewReader(avatarPNGBytes)); err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	var after models.BarberMember
	if err := database.DB.First(&after, member.ID).Error; err != nil {
		t.Fatalf("回读成员失败: %v", err)
	}
	if after.Avatar != old {
		t.Fatalf("上传不应写库，Avatar 由 %q 变为 %q", old, after.Avatar)
	}
	var count int64
	if err := database.DB.Model(&models.BarberMember{}).Count(&count).Error; err != nil {
		t.Fatalf("统计成员失败: %v", err)
	}
	if count != 1 {
		t.Fatalf("上传不应新增成员，实际 %d 个", count)
	}
}
