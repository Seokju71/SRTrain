package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"srtrain/internal/config"
	"srtrain/internal/media"
	"srtrain/internal/model"
)

func main() {
	a := app.NewWithID("local.srtrain.app")
	a.Settings().SetTheme(newKoreanTheme())

	win := a.NewWindow("SRTrain")
	win.Resize(fyne.NewSize(680, 480))
	win.CenterOnScreen()

	paths, err := config.ResolvePaths()
	if err != nil {
		showStartupError(win, "초기화 오류", fmt.Sprintf("실행 파일 경로를 확인할 수 없습니다:\n%v", err))
		win.ShowAndRun()
		return
	}

	// Pre-flight 1: Required models check (spec 3, 10)
	if missing := model.Validate(paths); len(missing) > 0 {
		showStartupError(win, "모델 파일 누락", model.FormatMissingMessage(paths, missing))
		win.ShowAndRun()
		return
	}

	// Pre-flight 2: ffmpeg / ffprobe check (spec 10)
	bins, err := media.FindBinaries(paths)
	if err != nil {
		msg := fmt.Sprintf(
			"ffmpeg 또는 ffprobe를 찾을 수 없습니다 (%v).\n\n"+
				"아래 방법 중 하나를 선택해 주세요:\n"+
				"  1. 시스템에 ffmpeg 설치 (예: brew install ffmpeg)\n"+
				"  2. ffmpeg와 ffprobe 실행 파일을 앱 폴더에 복사:\n"+
				"     %s\n\n"+
				"준비 후 앱을 다시 실행해 주세요.",
			err,
			paths.BaseDir,
		)
		showStartupError(win, "ffmpeg / ffprobe 누락", msg)
		win.ShowAndRun()
		return
	}

	cfg, _ := config.Load(paths.ConfigFile)
	physCores := config.PhysicalCores()

	queue := buildMainUI(win, paths, bins, cfg, physCores)
	win.SetOnClosed(func() {
		if queue != nil {
			queue.Shutdown()
		}
	})

	win.ShowAndRun()
}
