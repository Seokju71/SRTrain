package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"srtrain/internal/config"
)

var (
	ErrFFmpegNotFound  = errors.New("ffmpeg를 찾을 수 없습니다")
	ErrFFprobeNotFound = errors.New("ffprobe를 찾을 수 없습니다")
	ErrNoAudioStream   = errors.New("오디오 스트림이 없습니다")
)

// Binaries holds resolved paths for ffmpeg and ffprobe.
type Binaries struct {
	FFmpeg  string
	FFprobe string
}

// FindBinaries locates ffmpeg and ffprobe following spec 5.1 search order:
// 1. PATH (exec.LookPath)
// 2. macOS common paths (/usr/local/bin, /opt/homebrew/bin)
// 3. App folder copy (<executable_dir>/ffmpeg, <executable_dir>/ffprobe)
func FindBinaries(paths config.Paths) (Binaries, error) {
	ffmpegPath := findBinary("ffmpeg", paths.BundledFFmpeg)
	ffprobePath := findBinary("ffprobe", paths.BundledFFprobe)

	if ffmpegPath == "" {
		return Binaries{}, ErrFFmpegNotFound
	}
	if ffprobePath == "" {
		return Binaries{}, ErrFFprobeNotFound
	}
	return Binaries{
		FFmpeg:  ffmpegPath,
		FFprobe: ffprobePath,
	}, nil
}

func findBinary(name, bundledPath string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if runtime.GOOS == "darwin" {
		for _, dir := range []string{"/usr/local/bin", "/opt/homebrew/bin"} {
			candidate := filepath.Join(dir, name)
			if isExecutable(candidate) {
				return candidate
			}
		}
	}
	if bundledPath != "" && isExecutable(bundledPath) {
		return bundledPath
	}
	return ""
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// ProbeInfo contains basic media metadata extracted by ffprobe.
type ProbeInfo struct {
	Duration time.Duration
	HasAudio bool
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		Duration  string `json:"duration"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// Probe inspects a media file with ffprobe to verify audio stream existence and duration.
func Probe(ctx context.Context, ffprobePath, inputPath string) (ProbeInfo, error) {
	cmd := exec.CommandContext(
		ctx,
		ffprobePath,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		inputPath,
	)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ProbeInfo{}, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return ProbeInfo{}, fmt.Errorf("ffprobe 실패: %s", msg)
		}
		return ProbeInfo{}, fmt.Errorf("ffprobe 실패: %w", err)
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return ProbeInfo{}, fmt.Errorf("ffprobe 출력 파싱 실패: %w", err)
	}

	var info ProbeInfo
	var streamDur float64
	for _, s := range parsed.Streams {
		if s.CodecType == "audio" {
			info.HasAudio = true
			if streamDur == 0 && s.Duration != "" {
				if d, err := strconv.ParseFloat(s.Duration, 64); err == nil && d > 0 {
					streamDur = d
				}
			}
		}
	}

	if !info.HasAudio {
		return info, ErrNoAudioStream
	}

	if parsed.Format.Duration != "" {
		if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil && d > 0 {
			info.Duration = time.Duration(d * float64(time.Second))
		}
	}
	if info.Duration == 0 && streamDur > 0 {
		info.Duration = time.Duration(streamDur * float64(time.Second))
	}

	return info, nil
}

// ExtractWAV extracts the first audio stream into a 16kHz mono 16-bit PCM WAV file.
func ExtractWAV(ctx context.Context, ffmpegPath, inputPath, outputWAV string) error {
	cmd := exec.CommandContext(
		ctx,
		ffmpegPath,
		"-y",
		"-i", inputPath,
		"-vn",
		"-ac", "1",
		"-ar", "16000",
		"-c:a", "pcm_s16le",
		"-f", "wav",
		outputWAV,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			lines := strings.Split(msg, "\n")
			last := lines[len(lines)-1]
			return fmt.Errorf("ffmpeg 오디오 추출 실패: %s", last)
		}
		return fmt.Errorf("ffmpeg 오디오 추출 실패: %w", err)
	}
	return nil
}

var supportedExts = map[string]struct{}{
	".mp4": {}, ".mkv": {}, ".mov": {}, ".avi": {}, ".webm": {},
	".m4v": {}, ".wmv": {}, ".flv": {}, ".ts": {}, ".mts": {}, ".m2ts": {},
	".mpg": {}, ".mpeg": {}, ".3gp": {},
	".mp3": {}, ".wav": {}, ".m4a": {}, ".flac": {}, ".aac": {},
	".ogg": {}, ".opus": {}, ".wma": {},
}

// IsSupportedMediaExt performs the 1st-pass extension filter (final check is via ffprobe).
func IsSupportedMediaExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	_, ok := supportedExts[ext]
	return ok
}
