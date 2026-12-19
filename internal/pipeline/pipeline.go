package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"srtrain/internal/asr"
	"srtrain/internal/config"
	"srtrain/internal/media"
	"srtrain/internal/subtitle"
)

// ErrNoSpeechDetected is returned when VAD/ASR produces no non-empty speech segments.
var ErrNoSpeechDetected = errors.New("음성이 감지되지 않음")

// OverwriteAction represents the user's decision when an output SRT already exists.
type OverwriteAction int

const (
	OverwriteAllow OverwriteAction = iota
	OverwriteSkip
)

// Options configures a single-file transcription run.
type Options struct {
	Paths         config.Paths
	Binaries      media.Binaries
	Threads       int
	VADParams     asr.VADParams
	SubtitleRules subtitle.Rules
	OnProgress    func(progress float64) // 0.0 ~ 1.0
	OnOverwrite   func(targetPath string) OverwriteAction
}

// Result summarizes the outcome of processing one media file.
type Result struct {
	OutputPath   string
	UsedFallback bool
	DominantLang string
	SegmentCount int
	Duration     time.Duration
	Elapsed      time.Duration
	Skipped      bool
}

// ProcessFile runs the full end-to-end pipeline for a single input file:
// ffprobe -> ffmpeg WAV extraction -> Silero VAD + SenseVoice -> normalize -> SRT write -> cleanup.
func ProcessFile(ctx context.Context, inputPath string, opts Options) (Result, error) {
	started := time.Now()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	probeInfo, err := media.Probe(ctx, opts.Binaries.FFprobe, inputPath)
	if err != nil {
		return Result{}, err
	}

	targetPath := subtitle.DefaultSRTPath(inputPath)
	if _, statErr := os.Stat(targetPath); statErr == nil && opts.OnOverwrite != nil {
		if opts.OnOverwrite(targetPath) == OverwriteSkip {
			return Result{
				OutputPath: targetPath,
				Duration:   probeInfo.Duration,
				Elapsed:    time.Since(started),
				Skipped:    true,
			}, nil
		}
	}

	tmpFile, err := os.CreateTemp("", "srtrain-*.wav")
	if err != nil {
		return Result{}, fmt.Errorf("임시 WAV 파일 생성 실패: %w", err)
	}
	tmpWAV := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpWAV)

	if err := media.ExtractWAV(ctx, opts.Binaries.FFmpeg, inputPath, tmpWAV); err != nil {
		return Result{}, err
	}

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	rawSegments, err := asr.TranscribeWAV(
		ctx,
		opts.Paths,
		tmpWAV,
		opts.Threads,
		opts.VADParams,
		func(processed, total time.Duration) {
			if opts.OnProgress == nil {
				return
			}
			denom := total
			if denom <= 0 {
				denom = probeInfo.Duration
			}
			if denom <= 0 {
				return
			}
			p := float64(processed) / float64(denom)
			if p < 0 {
				p = 0
			}
			if p > 1 {
				p = 1
			}
			opts.OnProgress(p)
		},
	)
	if err != nil {
		return Result{}, err
	}

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	segments := subtitle.Normalize(rawSegments, opts.SubtitleRules)
	if len(segments) == 0 {
		return Result{}, ErrNoSpeechDetected
	}

	writtenPath, usedFallback, err := subtitle.WriteSRTWithFallback(
		inputPath,
		targetPath,
		opts.Paths.OutputDir,
		segments,
	)
	if err != nil {
		return Result{}, err
	}

	return Result{
		OutputPath:   writtenPath,
		UsedFallback: usedFallback,
		DominantLang: subtitle.DominantLang(segments),
		SegmentCount: len(segments),
		Duration:     probeInfo.Duration,
		Elapsed:      time.Since(started),
	}, nil
}
