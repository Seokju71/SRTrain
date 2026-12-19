package subtitle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultSRTPath returns the default output path next to the input media file.
func DefaultSRTPath(inputPath string) string {
	ext := filepath.Ext(inputPath)
	base := strings.TrimSuffix(inputPath, ext)
	return base + ".srt"
}

// FallbackSRTPath returns the fallback output path inside the app's output/ directory.
func FallbackSRTPath(inputPath, outputDir string) string {
	name := filepath.Base(inputPath)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return filepath.Join(outputDir, base+".srt")
}

// FormatSRT renders segments into standard UTF-8 (no BOM) SRT text.
func FormatSRT(segs []Segment) string {
	var b strings.Builder
	for i, s := range segs {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n",
			i+1,
			formatTimestamp(s.Start),
			formatTimestamp(s.End),
			s.Text,
		)
	}
	return b.String()
}

// WriteSRT writes segments to targetPath in UTF-8 without BOM.
func WriteSRT(targetPath string, segs []Segment) error {
	content := FormatSRT(segs)
	return os.WriteFile(targetPath, []byte(content), 0o644)
}

// WriteSRTWithFallback writes SRT to primaryPath; on failure, falls back to outputDir.
func WriteSRTWithFallback(inputPath, primaryPath, fallbackDir string, segs []Segment) (writtenPath string, usedFallback bool, err error) {
	if err := WriteSRT(primaryPath, segs); err == nil {
		return primaryPath, false, nil
	} else if fallbackDir == "" {
		return "", false, err
	}

	if mkErr := os.MkdirAll(fallbackDir, 0o755); mkErr != nil {
		return "", false, fmt.Errorf("폴백 출력 폴더 생성 실패: %w", mkErr)
	}

	fbPath := FallbackSRTPath(inputPath, fallbackDir)
	if fbErr := WriteSRT(fbPath, segs); fbErr != nil {
		return "", false, fmt.Errorf("SRT 저장 실패(폴백 포함): %w", fbErr)
	}
	return fbPath, true, nil
}

func formatTimestamp(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalMS := d.Milliseconds()
	ms := totalMS % 1000
	totalSec := totalMS / 1000
	sec := totalSec % 60
	totalMin := totalSec / 60
	min := totalMin % 60
	hours := totalMin / 60
	return fmt.Sprintf("%02d:%02d:%02d,%03d", hours, min, sec, ms)
}
