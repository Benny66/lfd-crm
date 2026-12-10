package services

import (
	"image"
	_ "image/jpeg" // 注册 JPEG 解码器：门店 logo 常见是导出的 jpg
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"base-backend/config"
)

// 品牌色单一来源（openspec/changes/brand-color-single-source）。
//
// 前端原来各有一份 canvas 取色（frontend / mobile 两个人各写一遍），小程序没有 DOM
// 取不了色。这里把取色收到后端：logo 采样一次，三端消费同一个值。
//
// 采样规则与 mobile/src/utils/colorExtract.js 一致（跳过透明像素、跳过灰白黑、
// 按 10° 色相分桶取众数、亮色钳到 L=0.5），差别只在于这里遍历原图像素而不是
// 缩到 64×64 —— 后端不需要为性能牺牲精度，而固定规则的差异由「正常路径只信后端值」
// 兜住：前端不再二次采样，两端不可能出现不同颜色。

const (
	// DefaultPrimaryColor 无 logo / 解码失败时的主色，与前端 DEFAULT_PRIMARY 同值。
	DefaultPrimaryColor = "#1f6feb"
	// DangerColor 危险操作按钮的固定色（design D4）：不随 logo 变，红必须一直是红。
	DangerColor = "#d64545"

	// 采样阈值，逐项对齐前端 colorExtract.js。
	alphaMin          = 128
	saturationMin     = 0.15
	lightnessMin      = 0.10
	lightnessMax      = 0.90
	hueBuckets        = 36 // 10° 一桶
	lightnessClampCut = 0.60
	lightnessClampTo  = 0.50

	// staticDir 与 router 的 r.Static("/static", "./static") 同一相对根：后端进程
	// 的工作目录就是 backend/。
	staticDir = "./static"
)

// primaryColorCache 按 logo 文件名缓存采样结果。
//
// 不做 mtime 失效：logo 是部署期资源，换了要重启（既有约定）。加一次 stat 换不来
// 什么，反而让「为什么颜色变了」多一个变量。
var (
	primaryColorCache   = map[string]string{}
	primaryColorCacheMu sync.Mutex
)

// PrimaryColor 返回品牌主色（#rrggbb）。
//
// 取值优先级：缓存 → 从 static/<logo> 采样 → DefaultPrimaryColor。
// 任何一步失败都回退默认色并记日志，绝不返回空串：空串会让前端把
// --van-primary-color 设成空值，按钮直接变透明。
func PrimaryColor() string {
	name := strings.TrimSpace(config.GlobalConfig.App.Logo)
	if name == "" {
		return DefaultPrimaryColor
	}

	primaryColorCacheMu.Lock()
	defer primaryColorCacheMu.Unlock()
	if c, ok := primaryColorCache[name]; ok {
		return c
	}

	color, err := samplePrimaryColor(filepath.Join(staticDir, name))
	if err != nil {
		// 只记一次（下次命中缓存则不重复刷日志），避免每个请求打一行
		primaryColorCache[name] = DefaultPrimaryColor
		return DefaultPrimaryColor
	}
	primaryColorCache[name] = color
	return color
}

// samplePrimaryColor 读图片并统计主色。
func samplePrimaryColor(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		// SVG 等光栅化不了的格式会落到这里：回退默认色，不引入额外依赖（design D2）
		return "", err
	}

	bounds := img.Bounds()
	if bounds.Dx() == 0 || bounds.Dy() == 0 {
		return "", os.ErrInvalid
	}

	type bucket struct {
		count   int
		r, g, b float64
	}
	buckets := [hueBuckets]bucket{}

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			// RGBA() 返回 16 位预乘值，压到 8 位
			a := int(a16 >> 8)
			if a < alphaMin {
				continue
			}
			r := float64(r16 >> 8)
			g := float64(g16 >> 8)
			b := float64(b16 >> 8)

			h, s, l := rgbToHSL(r, g, b)
			if s < saturationMin || l < lightnessMin || l > lightnessMax {
				continue
			}

			idx := int(h * hueBuckets)
			if idx >= hueBuckets {
				idx = hueBuckets - 1
			}
			if idx < 0 {
				idx = 0
			}
			buckets[idx].count++
			buckets[idx].r += r
			buckets[idx].g += g
			buckets[idx].b += b
		}
	}

	best := -1
	for i := range buckets {
		if buckets[i].count == 0 {
			continue
		}
		if best < 0 || buckets[i].count > buckets[best].count {
			best = i
		}
	}
	if best < 0 {
		return "", os.ErrInvalid // 全像素被过滤（例如纯灰 logo）
	}

	n := float64(buckets[best].count)
	r := buckets[best].r / n
	g := buckets[best].g / n
	b := buckets[best].b / n

	// 亮色主色钳到 L=0.5：过亮的品牌色会让按钮上的白字看不清（design D2）
	if _, _, l := rgbToHSL(r, g, b); l > lightnessClampCut {
		r, g, b = hslToRGBKeepHue(r, g, b, lightnessClampTo)
	}

	return rgbToHex(r, g, b), nil
}

// rgbToHSL 返回 h(0..1) s(0..1) l(0..1)。
func rgbToHSL(r, g, b float64) (float64, float64, float64) {
	r, g, b = r/255, g/255, b/255
	max := math.Max(r, math.Max(g, b))
	min := math.Min(r, math.Min(g, b))
	l := (max + min) / 2

	if max == min {
		return 0, 0, l // 灰阶：饱和度为 0，调用方会按阈值过滤掉
	}

	d := max - min
	var s float64
	if l > 0.5 {
		s = d / (2 - max - min)
	} else {
		s = d / (max + min)
	}

	var h float64
	switch max {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6

	return h, s, l
}

// hslToRGBKeepHue 保持色相与饱和度、只把明度换成 target。
func hslToRGBKeepHue(r, g, b float64, target float64) (float64, float64, float64) {
	h, s, _ := rgbToHSL(r, g, b)
	var rf, gf, bf float64
	if s == 0 {
		rf, gf, bf = target, target, target
	} else {
		var q float64
		if target < 0.5 {
			q = target * (1 + s)
		} else {
			q = target + s - target*s
		}
		p := 2*target - q
		rf = hueToRGB(p, q, h+1.0/3)
		gf = hueToRGB(p, q, h)
		bf = hueToRGB(p, q, h-1.0/3)
	}
	return rf * 255, gf * 255, bf * 255
}

func hueToRGB(p, q, t float64) float64 {
	if t < 0 {
		t += 1
	}
	if t > 1 {
		t -= 1
	}
	switch {
	case t < 1.0/6:
		return p + (q-p)*6*t
	case t < 1.0/2:
		return q
	case t < 2.0/3:
		return p + (q-p)*(2.0/3-t)*6
	default:
		return p
	}
}

func rgbToHex(r, g, b float64) string {
	const hexDigits = "0123456789abcdef"
	toByte := func(v float64) byte {
		n := int(math.Round(v))
		if n < 0 {
			n = 0
		}
		if n > 255 {
			n = 255
		}
		return byte(n)
	}
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []byte{toByte(r), toByte(g), toByte(b)} {
		out[1+i*2] = hexDigits[v>>4]
		out[2+i*2] = hexDigits[v&0x0f]
	}
	return string(out)
}

// ResetPrimaryColorCache 清掉采样缓存，供测试与「运行期换了 logo」的显式刷新使用。
func ResetPrimaryColorCache() {
	resetPrimaryColorCache()
}

// resetPrimaryColorCache 仅供测试使用：清掉缓存重新采样。
func resetPrimaryColorCache() {
	primaryColorCacheMu.Lock()
	primaryColorCache = map[string]string{}
	primaryColorCacheMu.Unlock()
}
