package services

import (
	"base-backend/config"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// withStaticLayout 在临时目录里铺出 backend 的目录形态（`./static/<logo>`），
// 并把测试进程的工作目录切过去——采样函数按相对路径读文件，与线上运行一致。
func withStaticLayout(t *testing.T, logoName string, write func(dir string) error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "static"), 0o755); err != nil {
		t.Fatalf("建 static 目录失败: %v", err)
	}
	if write != nil {
		if err := write(filepath.Join(dir, "static")); err != nil {
			t.Fatalf("写入测试资源失败: %v", err)
		}
	}

	originalLogo := config.GlobalConfig.App.Logo
	config.GlobalConfig.App.Logo = logoName
	ResetPrimaryColorCache()

	// Go 1.24+ 的 t.Chdir 会在测试结束时自动还原，且禁止并行测试里使用
	t.Chdir(dir)

	t.Cleanup(func() {
		config.GlobalConfig.App.Logo = originalLogo
		ResetPrimaryColorCache()
	})
}

// writeSolidPNG 生成纯色 PNG：颜色均匀的图最能验证「桶内取平均」不引入色偏。
func writeSolidPNG(path string, c color.RGBA) error {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// hslOf 解析 #rrggbb 的 HSL，供钳制断言使用。
func hslOf(t *testing.T, hex string) (h, s, l float64) {
	t.Helper()
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		t.Fatalf("解析颜色失败 %s: %v", hex, err)
	}
	return rgbToHSL(float64(r), float64(g), float64(b))
}

func TestPrimaryColor_SolidPNG(t *testing.T) {
	// 深藏青 #1b2a4a：L≈0.2，不会被钳制，采样结果应贴近原色
	withStaticLayout(t, "logo.png", func(dir string) error {
		return writeSolidPNG(filepath.Join(dir, "logo.png"), color.RGBA{R: 0x1b, G: 0x2a, B: 0x4a, A: 0xff})
	})

	got := PrimaryColor()
	if got != "#1b2a4a" {
		t.Fatalf("主色期望 #1b2a4a，实际 %s", got)
	}
}

func TestPrimaryColor_MissingLogoFallsBack(t *testing.T) {
	withStaticLayout(t, "not-exist.png", nil)

	if got := PrimaryColor(); got != DefaultPrimaryColor {
		t.Fatalf("文件缺失应回退 %s，实际 %s", DefaultPrimaryColor, got)
	}
}

func TestPrimaryColor_EmptyConfigFallsBack(t *testing.T) {
	withStaticLayout(t, "", nil)

	if got := PrimaryColor(); got != DefaultPrimaryColor {
		t.Fatalf("未配置 logo 应回退 %s，实际 %s", DefaultPrimaryColor, got)
	}
}

func TestPrimaryColor_SVGUnsupportedFallsBack(t *testing.T) {
	// SVG 无法用 image.Decode 解码：回退默认色而不是崩溃，这是 design D2 的取舍
	withStaticLayout(t, "logo.svg", func(dir string) error {
		return os.WriteFile(filepath.Join(dir, "logo.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644)
	})

	if got := PrimaryColor(); got != DefaultPrimaryColor {
		t.Fatalf("SVG 应回退 %s，实际 %s", DefaultPrimaryColor, got)
	}
}

func TestPrimaryColor_CacheHitOnlyDecodesOnce(t *testing.T) {
	withStaticLayout(t, "logo.png", func(dir string) error {
		return writeSolidPNG(filepath.Join(dir, "logo.png"), color.RGBA{R: 0x1b, G: 0x2a, B: 0x4a, A: 0xff})
	})

	first := PrimaryColor()
	if first != "#1b2a4a" {
		t.Fatalf("首次采样期望 #1b2a4a，实际 %s", first)
	}

	// 换掉文件内容但不改路径：缓存命中应返回旧值（证明没有每次请求重解码）
	if err := writeSolidPNG(filepath.Join(".", "static", "logo.png"), color.RGBA{R: 0xd6, G: 0x45, B: 0x45, A: 0xff}); err != nil {
		t.Fatalf("覆写 logo 失败: %v", err)
	}
	if second := PrimaryColor(); second != first {
		t.Fatalf("缓存未命中：文件已换但返回值变了（%s → %s）", first, second)
	}

	// 显式清缓存后才应看到新颜色
	ResetPrimaryColorCache()
	if third := PrimaryColor(); third == first {
		t.Fatalf("清缓存后应重新采样，实际仍是旧值 %s", third)
	}
}

func TestPrimaryColor_BrightColorIsClamped(t *testing.T) {
	// 亮黄 #ffe066：L≈0.70，超过 0.6 的钳制线，结果明度应落到 0.5
	withStaticLayout(t, "logo.png", func(dir string) error {
		return writeSolidPNG(filepath.Join(dir, "logo.png"), color.RGBA{R: 0xff, G: 0xe0, B: 0x66, A: 0xff})
	})

	got := PrimaryColor()
	h, s, l := hslOf(t, got)
	if l > 0.51 || l < 0.49 {
		t.Fatalf("亮色应被钳到 L≈0.5，实际 %s（L=%.3f）", got, l)
	}
	// 色相与饱和度必须保持：钳制只动明度，不能把黄色变成灰色
	if s < 0.5 {
		t.Fatalf("钳制不应改变饱和度，实际 %s（S=%.3f）", got, s)
	}
	if h < 0.1 || h > 0.2 {
		t.Fatalf("钳制不应改变色相，实际 %s（H=%.3f）", got, h)
	}
}

func TestPrimaryColor_AllGreyFallsBack(t *testing.T) {
	// 纯灰 logo（饱和度 0）全部像素会被过滤：宁可回退默认蓝，也不要给出灰色按钮
	withStaticLayout(t, "logo.png", func(dir string) error {
		return writeSolidPNG(filepath.Join(dir, "logo.png"), color.RGBA{R: 0x88, G: 0x88, B: 0x88, A: 0xff})
	})

	if got := PrimaryColor(); got != DefaultPrimaryColor {
		t.Fatalf("灰阶 logo 应回退 %s，实际 %s", DefaultPrimaryColor, got)
	}
}

func TestDangerColorIsStable(t *testing.T) {
	// 危险色是常量：不随 logo / 主色变化（design D4）
	if DangerColor != "#d64545" {
		t.Fatalf("危险色应为 #d64545，实际 %s", DangerColor)
	}
}
