package main

import (
	"image/color"
	"os"
	"path/filepath"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// koreanTheme wraps Fyne's default theme with a system CJK/Korean font so
// Hangul/CJK UI text renders cleanly without tofu boxes.
type koreanTheme struct {
	base fyne.Theme
	font fyne.Resource
}

func newKoreanTheme() fyne.Theme {
	base := theme.DefaultTheme()
	fontRes := loadSystemKoreanFont()
	if fontRes == nil {
		return base
	}
	return &koreanTheme{
		base: base,
		font: fontRes,
	}
}

func loadSystemKoreanFont() fyne.Resource {
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/System/Library/Fonts/Supplemental/AppleGothic.ttf",
			"/Library/Fonts/AppleGothic.ttf",
			"/System/Library/Fonts/AppleSDGothicNeo.ttc",
		}
	case "linux":
		candidates = []string{
			"/usr/share/fonts/truetype/nanum/NanumGothic.ttf",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		}
	}

	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err == nil && len(data) > 0 {
			return fyne.NewStaticResource(filepath.Base(p), data)
		}
	}
	return nil
}

func (t *koreanTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	return t.base.Color(name, variant)
}

func (t *koreanTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *koreanTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.base.Size(name)
}

func (t *koreanTheme) Font(style fyne.TextStyle) fyne.Resource {
	if t.font != nil {
		return t.font
	}
	return t.base.Font(style)
}
