// Package storage 提供文件存储抽象。
//
// 当前实现为本地磁盘（阶段 0 拍板：本地磁盘 + Nginx，接口抽象预留对象存储）。
// 换对象存储时只需新增一个实现 Store 的类型，service 与 controller 不用改。
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// 存储相关错误
var (
	ErrNoSpace    = errors.New("存储空间不足，请联系管理员")
	ErrBadPath    = errors.New("非法的存储路径")
	ErrFileAbsent = errors.New("文件不存在")
)

// MinFreeBytes 落盘前要求的最小可用空间（500MB）。
const MinFreeBytes uint64 = 500 * 1024 * 1024

// Store 文件存储接口。
type Store interface {
	// Save 写入文件并返回相对路径与字节数。relDir 为相对存储根目录的子目录（如 barber_haircut/12）。
	Save(relDir, ext string, r io.Reader) (relPath string, size int64, err error)
	// Open 打开文件读取。
	Open(relPath string) (io.ReadCloser, error)
	// Delete 删除单个文件。
	Delete(relPath string) error
	// DeleteDir 删除整个相对目录（回收站物理清理用）。
	DeleteDir(relDir string) error
}

// LocalStore 本地磁盘实现。
type LocalStore struct {
	root string
}

// NewLocalStore 创建本地存储，root 为存储根目录。
func NewLocalStore(root string) *LocalStore {
	return &LocalStore{root: root}
}

// Root 返回存储根目录。
func (s *LocalStore) Root() string { return s.root }

// randomName 生成 16 位十六进制随机文件名，不使用原文件名（避免路径穿越与重名）。
func randomName() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// extOf 归一化扩展名（含前导点），只允许白名单内的图片扩展名。
func extOf(ext string) (string, error) {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
		return ext, nil
	}
	return "", fmt.Errorf("不支持的图片扩展名: %s", ext)
}

// Save 落盘。失败时不留下半截文件。
func (s *LocalStore) Save(relDir, ext string, r io.Reader) (string, int64, error) {
	cleanExt, err := extOf(ext)
	if err != nil {
		return "", 0, err
	}
	if free, err := s.freeBytes(); err == nil && free < MinFreeBytes {
		return "", 0, ErrNoSpace
	}

	dir := filepath.Join(s.root, filepath.Clean(relDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	name, err := randomName()
	if err != nil {
		return "", 0, err
	}
	relPath := filepath.ToSlash(filepath.Join(relDir, name+cleanExt))
	absPath := filepath.Join(s.root, filepath.FromSlash(relPath))

	f, err := os.Create(absPath)
	if err != nil {
		return "", 0, err
	}
	size, copyErr := io.Copy(f, r)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(absPath)
		if copyErr != nil {
			return "", 0, copyErr
		}
		return "", 0, closeErr
	}
	return relPath, size, nil
}

// Open 打开文件。
func (s *LocalStore) Open(relPath string) (io.ReadCloser, error) {
	abs, err := s.abs(relPath)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrFileAbsent
		}
		return nil, err
	}
	return f, nil
}

// Delete 删除单个文件；文件已不存在视为成功（幂等）。
func (s *LocalStore) Delete(relPath string) error {
	abs, err := s.abs(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// DeleteDir 删除相对目录（含其中全部文件）。
func (s *LocalStore) DeleteDir(relDir string) error {
	abs, err := s.abs(relDir)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(abs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// abs 把相对路径解析为绝对路径，并阻止逃逸出存储根目录。
func (s *LocalStore) abs(relPath string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(relPath))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." ||
		len(clean) >= 3 && clean[:3] == ".."+string(filepath.Separator) {
		return "", ErrBadPath
	}
	rootAbs, err := filepath.Abs(s.root)
	if err != nil {
		return "", err
	}
	full := filepath.Join(rootAbs, clean)
	if rel, err := filepath.Rel(rootAbs, full); err != nil || rel == ".." ||
		(len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator)) {
		return "", ErrBadPath
	}
	return full, nil
}
