package model

import (
	"fmt"
	"os"
	"strings"

	"srtrain/internal/config"
)

// MissingFile describes a required model file that was not found.
type MissingFile struct {
	Label   string
	RelPath string
	AbsPath string
}

// Validate checks that all required ASR and VAD model files exist and are non-empty.
func Validate(paths config.Paths) []MissingFile {
	required := []MissingFile{
		{
			Label:   "SenseVoice ONNX 모델 (int8)",
			RelPath: "models/sense-voice/model.int8.onnx",
			AbsPath: paths.SenseVoiceModel,
		},
		{
			Label:   "SenseVoice 토큰 파일",
			RelPath: "models/sense-voice/tokens.txt",
			AbsPath: paths.SenseVoiceTokens,
		},
		{
			Label:   "Silero VAD 모델",
			RelPath: "models/silero_vad.onnx",
			AbsPath: paths.SileroVADModel,
		},
	}

	var missing []MissingFile
	for _, f := range required {
		info, err := os.Stat(f.AbsPath)
		if err != nil || info.IsDir() || info.Size() == 0 {
			missing = append(missing, f)
		}
	}
	return missing
}

// FormatMissingMessage builds a user-facing message listing missing model files.
func FormatMissingMessage(paths config.Paths, missing []MissingFile) string {
	var b strings.Builder
	b.WriteString("필요한 모델 파일이 없습니다.\n\n")
	b.WriteString(fmt.Sprintf("모델 폴더 위치:\n%s\n\n", paths.ModelsDir))
	b.WriteString("누락된 파일:\n")
	for _, m := range missing {
		b.WriteString(fmt.Sprintf("  - %s (%s)\n", m.RelPath, m.Label))
	}
	b.WriteString("\n위 위치에 모델 파일을 배치한 뒤 앱을 다시 실행해 주세요.")
	return b.String()
}
