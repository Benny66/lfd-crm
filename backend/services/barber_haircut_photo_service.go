// 理发记录照片的存取、签名访问与回收站物理清理。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 上传顺序刻意是「先校验 → 先落盘 → 后写库 → 写库失败删文件」：
// 文件系统没有事务，唯一能保证「不留孤儿文件」的做法就是失败时补偿删除。
package services

import (
	"base-backend/database"
	"base-backend/internal/storage"
	"base-backend/models"
	"base-backend/utils"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// 照片相关错误
var (
	ErrPhotoNeedsConsent = errors.New("需先取得照片使用同意")
	ErrPhotoLimitReached = errors.New("单条记录最多 9 张照片")
	ErrPhotoTooLarge     = errors.New("单张照片不得超过 5MB")
	ErrPhotoType         = errors.New("仅支持 jpg/png/webp 格式的照片")
	ErrPhotoNotFound     = errors.New("照片不存在")
	ErrPhotoNotBelong    = errors.New("照片不属于该理发记录")
)

// HaircutPhotoUpload 一张待上传照片。
type HaircutPhotoUpload struct {
	Filename string
	Size     int64
	Reader   io.Reader
}

var (
	storeOnce sync.Once
	storeInst storage.Store
)

// InitHaircutStorage 初始化照片存储（应用启动时调用一次）。
func InitHaircutStorage(root string) {
	storeOnce.Do(func() {
		storeInst = storage.NewLocalStore(root)
	})
}

// HaircutStorage 返回照片存储实现，未初始化时用默认目录 ./uploads。
func HaircutStorage() storage.Store {
	InitHaircutStorage("./uploads")
	return storeInst
}

// photoDir 记录的照片目录（单店不按门店隔离，多店化时在此加 store_id）。
func photoDir(recordID uint) string {
	return fmt.Sprintf("barber_haircut/%d", recordID)
}

// hasPhotoConsent 判断成员是否已有照片使用同意留痕。
func hasPhotoConsent(memberID uint) (bool, error) {
	var cnt int64
	if err := database.DB.Model(&models.BarberConsentLog{}).
		Where("member_id = ? AND consent_type = ?", memberID, models.ConsentTypePhoto).
		Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// sniffMime 读取前 512 字节判断真实类型，避免只信客户端声明的 Content-Type。
func sniffMime(r io.Reader) (mime string, rest io.Reader, err error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", nil, err
	}
	head = head[:n]
	mime = http.DetectContentType(head)
	// 部分 webp 会被识别为 application/octet-stream，用 RIFF....WEBP 魔数兜底
	if mime != models.MimeWEBP && len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		mime = models.MimeWEBP
	}
	return mime, io.MultiReader(bytes.NewReader(head), r), nil
}

// extForMime 返回落盘扩展名。
func extForMime(mime string) string {
	switch mime {
	case models.MimePNG:
		return ".png"
	case models.MimeWEBP:
		return ".webp"
	default:
		return ".jpg"
	}
}

// UploadHaircutPhotos 为记录上传照片（可一次多张）。
func UploadHaircutPhotos(recordID uint, files []HaircutPhotoUpload, uploaderID uint) ([]HaircutPhotoView, error) {
	if len(files) == 0 {
		return nil, errors.New("请选择要上传的照片")
	}

	var record models.BarberHaircutRecord
	if err := database.DB.First(&record, recordID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrHaircutNotFound
		}
		return nil, err
	}

	// 照片使用同意门禁：服务端判定，不依赖前端隐藏按钮
	consented, err := hasPhotoConsent(record.MemberID)
	if err != nil {
		return nil, err
	}
	if !consented {
		return nil, ErrPhotoNeedsConsent
	}

	var current int64
	if err := database.DB.Model(&models.BarberHaircutPhoto{}).
		Where("record_id = ?", recordID).Count(&current).Error; err != nil {
		return nil, err
	}
	if int(current)+len(files) > models.HaircutPhotoMaxPerRecord {
		return nil, ErrPhotoLimitReached
	}

	store := HaircutStorage()
	saved := make([]struct {
		path string
		mime string
		size int64
	}, 0, len(files))

	cleanup := func() {
		for _, f := range saved {
			_ = store.Delete(f.path)
		}
	}

	for _, f := range files {
		if f.Size > models.HaircutPhotoMaxBytes {
			cleanup()
			return nil, ErrPhotoTooLarge
		}
		mime, reader, err := sniffMime(f.Reader)
		if err != nil {
			cleanup()
			return nil, err
		}
		if !models.IsAllowedHaircutPhotoMime(mime) {
			cleanup()
			return nil, ErrPhotoType
		}
		path, size, err := store.Save(photoDir(recordID), extForMime(mime), reader)
		if err != nil {
			cleanup()
			return nil, err
		}
		if size > models.HaircutPhotoMaxBytes {
			_ = store.Delete(path)
			cleanup()
			return nil, ErrPhotoTooLarge
		}
		saved = append(saved, struct {
			path string
			mime string
			size int64
		}{path: path, mime: mime, size: size})
	}

	views := make([]HaircutPhotoView, 0, len(saved))
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var maxSort int
		tx.Model(&models.BarberHaircutPhoto{}).
			Where("record_id = ?", recordID).
			Select("COALESCE(MAX(sort_no), 0)").Scan(&maxSort)

		createdIDs := make([]uint, 0, len(saved))
		for i, s := range saved {
			photo := models.BarberHaircutPhoto{
				RecordID:    recordID,
				StoragePath: s.path,
				MimeType:    s.mime,
				SizeBytes:   s.size,
				Angle:       models.HaircutPhotoAngleOther,
				SortNo:      maxSort + i + 1,
				UploaderID:  uploaderID,
			}
			if err := tx.Create(&photo).Error; err != nil {
				return err
			}
			createdIDs = append(createdIDs, photo.ID)
		}

		updates := map[string]interface{}{
			"photo_count": int(current) + len(createdIDs),
		}
		// 首张自动成为封面
		if record.CoverPhotoID == 0 && len(createdIDs) > 0 {
			updates["cover_photo_id"] = createdIDs[0]
		}
		if err := tx.Model(&models.BarberHaircutRecord{}).
			Where("id = ?", recordID).Updates(updates).Error; err != nil {
			return err
		}

		var photos []models.BarberHaircutPhoto
		if err := tx.Where("id IN ?", createdIDs).Order("sort_no asc").Find(&photos).Error; err != nil {
			return err
		}
		for _, p := range photos {
			views = append(views, HaircutPhotoView{
				ID:        p.ID,
				Angle:     p.Angle,
				SortNo:    p.SortNo,
				MimeType:  p.MimeType,
				SizeBytes: p.SizeBytes,
				URL:       utils.SignPhotoURL(p.ID, utils.PhotoURLTTL),
			})
		}
		return nil
	})
	if err != nil {
		cleanup()
		return nil, err
	}
	return views, nil
}

// UpdateHaircutPhoto 修改照片角度/排序。
func UpdateHaircutPhoto(recordID, photoID uint, angle, sortNo int) error {
	if !models.ValidateHaircutPhotoAngle(angle) {
		return errors.New("照片角度不合法")
	}
	var photo models.BarberHaircutPhoto
	if err := database.DB.Where("id = ? AND record_id = ?", photoID, recordID).First(&photo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPhotoNotFound
		}
		return err
	}
	updates := map[string]interface{}{"angle": angle}
	if sortNo > 0 {
		updates["sort_no"] = sortNo
	}
	return database.DB.Model(&photo).Updates(updates).Error
}

// SetHaircutCover 指定封面（封面唯一，旧的自动让位）。
func SetHaircutCover(recordID, photoID uint) error {
	ok, err := photoBelongs(recordID, photoID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrPhotoNotBelong
	}
	return database.DB.Model(&models.BarberHaircutRecord{}).
		Where("id = ?", recordID).
		Update("cover_photo_id", photoID).Error
}

// photoBelongs 判断照片是否属于该记录且未被删除。
func photoBelongs(recordID, photoID uint) (bool, error) {
	var cnt int64
	if err := database.DB.Model(&models.BarberHaircutPhoto{}).
		Where("id = ? AND record_id = ?", photoID, recordID).
		Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// DeleteHaircutPhoto 删除单张照片（软删），同步封面与计数。
func DeleteHaircutPhoto(recordID, photoID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var photo models.BarberHaircutPhoto
		if err := tx.Where("id = ? AND record_id = ?", photoID, recordID).First(&photo).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPhotoNotFound
			}
			return err
		}
		if err := tx.Delete(&photo).Error; err != nil {
			return err
		}
		// 重算计数与封面
		var remaining []models.BarberHaircutPhoto
		if err := tx.Where("record_id = ?", recordID).Order("sort_no asc, id asc").Find(&remaining).Error; err != nil {
			return err
		}
		updates := map[string]interface{}{"photo_count": len(remaining)}
		var record models.BarberHaircutRecord
		if err := tx.Select("id, cover_photo_id").First(&record, recordID).Error; err != nil {
			return err
		}
		if record.CoverPhotoID == photoID {
			if len(remaining) > 0 {
				updates["cover_photo_id"] = remaining[0].ID
			} else {
				updates["cover_photo_id"] = 0
			}
		}
		return tx.Model(&models.BarberHaircutRecord{}).
			Where("id = ?", recordID).Updates(updates).Error
	})
}

// GetHaircutPhotoFile 返回照片文件流与内容类型（供签名读取接口使用）。
func GetHaircutPhotoFile(photoID uint) (io.ReadCloser, string, error) {
	var photo models.BarberHaircutPhoto
	if err := database.DB.First(&photo, photoID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", ErrPhotoNotFound
		}
		return nil, "", err
	}
	f, err := HaircutStorage().Open(photo.StoragePath)
	if err != nil {
		if errors.Is(err, storage.ErrFileAbsent) {
			return nil, "", ErrPhotoNotFound
		}
		return nil, "", err
	}
	return f, photo.MimeType, nil
}

// CleanupDeletedHaircutRecords 物理清理回收站中超期的记录与照片文件。
func CleanupDeletedHaircutRecords() (int, error) {
	deadline := time.Now().Add(-models.HaircutRecycleDays * 24 * time.Hour)
	var records []models.BarberHaircutRecord
	if err := database.DB.Unscoped().
		Where("deleted_at IS NOT NULL AND deleted_at < ?", deadline).
		Find(&records).Error; err != nil {
		return 0, err
	}
	if len(records) == 0 {
		return 0, nil
	}

	cleaned := 0
	for _, r := range records {
		err := database.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Unscoped().Where("record_id = ?", r.ID).
				Delete(&models.BarberHaircutPhoto{}).Error; err != nil {
				return err
			}
			return tx.Unscoped().Delete(&models.BarberHaircutRecord{}, r.ID).Error
		})
		if err != nil {
			return cleaned, err
		}
		// 文件删除失败不影响数据库清理结果，只记录在日志里
		if err := HaircutStorage().DeleteDir(photoDir(r.ID)); err != nil {
			fmt.Printf("[haircut] 清理照片目录失败 record=%d: %v\n", r.ID, err)
		}
		cleaned++
	}
	return cleaned, nil
}

// TrimPhotoFilename 去掉可能带路径的文件名，仅用于日志与错误提示。
func TrimPhotoFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		return name[idx+1:]
	}
	return name
}
