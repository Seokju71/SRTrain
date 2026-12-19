package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"srtrain/internal/asr"
	"srtrain/internal/config"
	"srtrain/internal/media"
	"srtrain/internal/model"
	"srtrain/internal/pipeline"
	"srtrain/internal/subtitle"
)

func main() {
	threadsFlag := flag.Int("threads", 0, "number of ASR threads (0 = auto)")
	baseDirFlag := flag.String("base-dir", "", "override executable base directory")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "사용법: srtrain-cli [-threads N] <미디어 파일...>\n")
		os.Exit(1)
	}

	var paths config.Paths
	if *baseDirFlag != "" {
		paths = config.PathsFromBaseDir(*baseDirFlag)
	} else {
		var err error
		paths, err = config.ResolvePaths()
		if err != nil {
			fmt.Fprintf(os.Stderr, "경로 계산 실패: %v\n", err)
			os.Exit(1)
		}
	}

	if missing := model.Validate(paths); len(missing) > 0 {
		fmt.Fprintln(os.Stderr, model.FormatMissingMessage(paths, missing))
		os.Exit(1)
	}

	bins, err := media.FindBinaries(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "미디어 도구 오류: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(paths.ConfigFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "설정 로드 경고: %v (기본값 사용)\n", err)
	}

	physCores := config.PhysicalCores()
	requestedThreads := cfg.Threads
	if *threadsFlag > 0 {
		requestedThreads = *threadsFlag
	}
	effectiveThreads := config.EffectiveThreads(requestedThreads, physCores)

	fmt.Printf("SRTrain CLI | 물리 코어: %d | 사용 스레드: %d | ffmpeg: %s\n",
		physCores, effectiveThreads, bins.FFmpeg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts := pipeline.Options{
		Paths:         paths,
		Binaries:      bins,
		Threads:       effectiveThreads,
		VADParams:     asr.DefaultVADParams(),
		SubtitleRules: subtitle.DefaultRules(),
	}

	exitCode := 0
	for _, inputPath := range files {
		if ctx.Err() != nil {
			break
		}
		fmt.Printf("\n[처리 시작] %s\n", inputPath)

		lastPct := -1
		opts.OnProgress = func(p float64) {
			pct := int(p * 100)
			if pct != lastPct && (pct%10 == 0 || pct == 100) {
				fmt.Printf("  진행률: %d%%\n", pct)
				lastPct = pct
			}
		}

		res, err := pipeline.ProcessFile(ctx, inputPath, opts)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				fmt.Printf("[취소됨] %s\n", inputPath)
			} else {
				fmt.Fprintf(os.Stderr, "[실패] %s: %v\n", inputPath, err)
				exitCode = 1
			}
			continue
		}

		rtf := 0.0
		if res.Duration > 0 {
			rtf = res.Elapsed.Seconds() / res.Duration.Seconds()
		}
		fmt.Printf("[완료] 언어: %s | 세그먼트: %d | 영상 길이: %s | 처리 시간: %s (RTF: %.3f)\n",
			res.DominantLang, res.SegmentCount, res.Duration.Round(100*1e6), res.Elapsed.Round(10*1e6), rtf)
		fmt.Printf("       출력: %s\n", res.OutputPath)
	}

	os.Exit(exitCode)
}
