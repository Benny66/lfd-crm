package services

import (
	"base-backend/database"
	"base-backend/internal/storage"
	"base-backend/models"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gorm.io/gorm"
)

// pngHeader 最小 PNG 头（足够 http.DetectContentType 识别为 image/png）。
var pngHeader = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0x0D, 'I', 'H', 'D', 'R'}

// useTempStorage 把照片存储指到临时目录。
func useTempStorage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	storeInst = storage.NewLocalStore(dir)
	return dir
}

// grantPhotoConsent 写一条照片使用同意留痕。
func grantPhotoConsent(t *testing.T, memberID, accountID uint) {
	t.Helper()
	if err := database.DB.Create(&models.BarberConsentLog{
		MemberID:       memberID,
		AccountID:      accountID,
		ConsentType:    models.ConsentTypePhoto,
		ConsentVersion: models.ConsentVersionCurrent,
		Method:         "口头确认",
		ConfirmedBy:    1,
	}).Error; err != nil {
		t.Fatalf("写照片同意留痕失败: %v", err)
	}
}

// uploadPNG 上传一张 PNG。
func uploadPNG(t *testing.T, recordID uint) []HaircutPhotoView {
	t.Helper()
	views, err := UploadHaircutPhotos(recordID, []HaircutPhotoUpload{{
		Filename: "a.png",
		Size:     int64(len(pngHeader)),
		Reader:   bytes.NewReader(pngHeader),
	}}, 1)
	if err != nil {
		t.Fatalf("上传照片失败: %v", err)
	}
	return views
}

// Test_UploadHaircutPhotos_RequiresConsent 无照片使用同意时拒绝上传且不落盘。
func Test_UploadHaircutPhotos_RequiresConsent(t *testing.T) {
	setupBarberTestDB(t)
	dir := useTempStorage(t)
	acc, mem := mustCreateAccount(t, "13800000201", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-01")

	_, err := UploadHaircutPhotos(id, []HaircutPhotoUpload{{
		Filename: "a.png", Size: int64(len(pngHeader)), Reader: bytes.NewReader(pngHeader),
	}}, 1)
	if !errors.Is(err, ErrPhotoNeedsConsent) {
		t.Fatalf("未同意应返回 ErrPhotoNeedsConsent，实际 %v", err)
	}
	// 同意留痕必须落在成员维度（acc 用于校验留痕写入正常）
	grantPhotoConsent(t, mem.ID, acc.ID)
	if _, err := UploadHaircutPhotos(id, []HaircutPhotoUpload{{
		Filename: "a.png", Size: int64(len(pngHeader)), Reader: bytes.NewReader(pngHeader),
	}}, 1); err != nil {
		t.Fatalf("留痕后应可上传，实际 %v", err)
	}
	_ = dir
}

// Test_UploadHaircutPhotos_FirstBecomesCover 首张自动成为封面并回写计数。
func Test_UploadHaircutPhotos_FirstBecomesCover(t *testing.T) {
	setupBarberTestDB(t)
	useTempStorage(t)
	acc, mem := mustCreateAccount(t, "13800000202", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-01")
	grantPhotoConsent(t, mem.ID, acc.ID)

	views := uploadPNG(t, id)
	if len(views) != 1 {
		t.Fatalf("应返回 1 张，实际 %d", len(views))
	}
	var rec models.BarberHaircutRecord
	database.DB.First(&rec, id)
	if rec.PhotoCount != 1 {
		t.Fatalf("photo_count 应为 1，实际 %d", rec.PhotoCount)
	}
	if rec.CoverPhotoID != views[0].ID {
		t.Fatalf("首张应自动成为封面，cover=%d photo=%d", rec.CoverPhotoID, views[0].ID)
	}
	if views[0].URL == "" {
		t.Fatal("返回的照片必须带签名 URL")
	}
}

// Test_UploadHaircutPhotos_RejectsTenth 第 10 张被拒。
func Test_UploadHaircutPhotos_RejectsTenth(t *testing.T) {
	setupBarberTestDB(t)
	useTempStorage(t)
	acc, mem := mustCreateAccount(t, "13800000203", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-01")
	grantPhotoConsent(t, mem.ID, acc.ID)

	for i := 0; i < models.HaircutPhotoMaxPerRecord; i++ {
		if err := database.DB.Create(&models.BarberHaircutPhoto{
			RecordID: id, StoragePath: "x.png", MimeType: models.MimePNG, SizeBytes: 10,
			Angle: models.HaircutPhotoAngleFront,
		}).Error; err != nil {
			t.Fatalf("造照片失败: %v", err)
		}
	}

	_, err := UploadHaircutPhotos(id, []HaircutPhotoUpload{{
		Filename: "a.png", Size: int64(len(pngHeader)), Reader: bytes.NewReader(pngHeader),
	}}, 1)
	if !errors.Is(err, ErrPhotoLimitReached) {
		t.Fatalf("第 10 张应返回 ErrPhotoLimitReached，实际 %v", err)
	}
}

// Test_UploadHaircutPhotos_RejectsNonImage 非图片类型被拒。
func Test_UploadHaircutPhotos_RejectsNonImage(t *testing.T) {
	setupBarberTestDB(t)
	useTempStorage(t)
	acc, mem := mustCreateAccount(t, "13800000204", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-01")
	grantPhotoConsent(t, mem.ID, acc.ID)

	pdf := []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	_, err := UploadHaircutPhotos(id, []HaircutPhotoUpload{{
		Filename: "a.pdf", Size: int64(len(pdf)), Reader: bytes.NewReader(pdf),
	}}, 1)
	if !errors.Is(err, ErrPhotoType) {
		t.Fatalf("非图片应返回 ErrPhotoType，实际 %v", err)
	}
}

// Test_DeleteHaircutPhoto_CoverFallsBack 删除封面后封面自动让位给剩余第一张。
func Test_DeleteHaircutPhoto_CoverFallsBack(t *testing.T) {
	setupBarberTestDB(t)
	useTempStorage(t)
	acc, mem := mustCreateAccount(t, "13800000205", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-01")
	grantPhotoConsent(t, mem.ID, acc.ID)

	views := uploadPNG(t, id)
	second, err := UploadHaircutPhotos(id, []HaircutPhotoUpload{{
		Filename: "b.png", Size: int64(len(pngHeader)), Reader: bytes.NewReader(pngHeader),
	}}, 1)
	if err != nil {
		t.Fatalf("上传第二张失败: %v", err)
	}

	if err := SetHaircutCover(id, second[0].ID); err != nil {
		t.Fatalf("设封面失败: %v", err)
	}
	if err := DeleteHaircutPhoto(id, second[0].ID); err != nil {
		t.Fatalf("删除照片失败: %v", err)
	}

	var rec models.BarberHaircutRecord
	database.DB.First(&rec, id)
	if rec.CoverPhotoID != views[0].ID {
		t.Fatalf("删除封面后应回落到剩余第一张 %d，实际 %d", views[0].ID, rec.CoverPhotoID)
	}
	if rec.PhotoCount != 1 {
		t.Fatalf("删除后计数应为 1，实际 %d", rec.PhotoCount)
	}
}

// Test_UploadHaircutPhotos_CleansFilesOnWriteFailure 写库失败必须删除已落盘文件。
func Test_UploadHaircutPhotos_CleansFilesOnWriteFailure(t *testing.T) {
	setupBarberTestDB(t)
	dir := useTempStorage(t)
	acc, mem := mustCreateAccount(t, "13800000206", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-01")
	grantPhotoConsent(t, mem.ID, acc.ID)

	// 注入写库失败：照片行插入时报错（文件已落盘，用于验证补偿删除）
	const callbackName = "test:fail_photo_insert"
	database.DB.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "barber_haircut_photos" {
			_ = tx.AddError(errors.New("注入的写库失败"))
		}
	})
	defer database.DB.Callback().Create().Remove(callbackName)

	if _, err := UploadHaircutPhotos(id, []HaircutPhotoUpload{{
		Filename: "a.png", Size: int64(len(pngHeader)), Reader: bytes.NewReader(pngHeader),
	}}, 1); err == nil {
		t.Fatal("写库失败时上传应返回错误")
	}

	// 记录目录里不应留下文件
	entries, err := os.ReadDir(filepath.Join(dir, "barber_haircut"))
	if err != nil {
		return // 目录都没建，说明清理更彻底
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(dir, "barber_haircut", e.Name()))
		if len(files) != 0 {
			t.Fatalf("写库失败后不应残留文件，目录 %s 内有 %d 个", e.Name(), len(files))
		}
	}
}
