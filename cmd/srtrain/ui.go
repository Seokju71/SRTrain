package main

import (
	"context"
	"fmt"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"srtrain/internal/config"
	"srtrain/internal/media"
)

// dropZoneWidget is a clickable bordered area for drag-and-drop or file selection.
type dropZoneWidget struct {
	widget.BaseWidget
	onTap func()
}

func newDropZone(onTap func()) *dropZoneWidget {
	d := &dropZoneWidget{onTap: onTap}
	d.ExtendBaseWidget(d)
	return d
}

func (d *dropZoneWidget) Tapped(*fyne.PointEvent) {
	if d.onTap != nil {
		d.onTap()
	}
}

func (d *dropZoneWidget) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(color.NRGBA{R: 128, G: 128, B: 128, A: 24})
	bg.CornerRadius = 8
	bg.StrokeColor = color.NRGBA{R: 128, G: 128, B: 128, A: 110}
	bg.StrokeWidth = 1.5

	title := widget.NewLabelWithStyle("동영상을 여기로 드래그", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	sub := widget.NewLabelWithStyle("(또는 클릭해서 파일 선택)", fyne.TextAlignCenter, fyne.TextStyle{})

	textBox := container.NewVBox(
		layout.NewSpacer(),
		title,
		sub,
		layout.NewSpacer(),
	)
	root := container.NewStack(bg, container.NewPadded(textBox))
	return &dropZoneRenderer{root: root}
}

type dropZoneRenderer struct {
	root fyne.CanvasObject
}

func (r *dropZoneRenderer) Layout(size fyne.Size)  { r.root.Resize(size) }
func (r *dropZoneRenderer) MinSize() fyne.Size     { return fyne.NewSize(360, 110) }
func (r *dropZoneRenderer) Refresh()               { r.root.Refresh() }
func (r *dropZoneRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.root} }
func (r *dropZoneRenderer) Destroy()               {}

// showStartupError displays a clean guidance screen when models or ffmpeg/ffprobe are missing.
func showStartupError(win fyne.Window, heading, message string) {
	title := widget.NewLabelWithStyle(heading, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	body := widget.NewLabel(message)
	body.Wrapping = fyne.TextWrapWord

	closeBtn := widget.NewButton("종료", func() {
		win.Close()
	})
	closeBtn.Importance = widget.HighImportance

	content := container.NewBorder(
		container.NewVBox(title, widget.NewSeparator()),
		container.NewHBox(layout.NewSpacer(), closeBtn),
		nil,
		nil,
		container.NewVScroll(body),
	)
	win.SetContent(container.NewPadded(content))
}

func buildMainUI(
	win fyne.Window,
	paths config.Paths,
	bins media.Binaries,
	cfg config.Config,
	physCores int,
) *QueueManager {
	noticeLabel := widget.NewLabel("")
	noticeLabel.Wrapping = fyne.TextWrapWord
	noticeLabel.Hide()

	setNotice := func(msg string) {
		if msg == "" {
			noticeLabel.SetText("")
			noticeLabel.Hide()
			return
		}
		noticeLabel.SetText(msg)
		noticeLabel.Show()
	}

	var queue *QueueManager
	var fileList *widget.List
	var cancelBtn *widget.Button

	refreshUI := func() {
		fyne.Do(func() {
			if fileList != nil {
				fileList.Refresh()
			}
			if cancelBtn != nil && queue != nil {
				if queue.IsRunning() {
					cancelBtn.Enable()
				} else {
					cancelBtn.Disable()
				}
			}
		})
	}

	promptOverwrite := func(targetPath string, hasMoreInQueue bool) OverwriteChoice {
		return askOverwriteOnUIThread(queue.appCtx, win, targetPath, hasMoreInQueue)
	}

	initialEffective := config.EffectiveThreads(cfg.Threads, physCores)
	queue = NewQueueManager(paths, bins, initialEffective, refreshUI, promptOverwrite)

	enqueuePaths := func(rawPaths []string) {
		var accepted []string
		var rejected []string
		for _, p := range rawPaths {
			if media.IsSupportedMediaExt(p) {
				accepted = append(accepted, p)
			} else {
				rejected = append(rejected, filepath.Base(p))
			}
		}

		if len(rejected) > 0 {
			setNotice(fmt.Sprintf("지원하지 않는 파일 제외: %s", strings.Join(rejected, ", ")))
		} else {
			setNotice("")
		}

		if len(accepted) > 0 {
			queue.Enqueue(accepted)
		}
	}

	// 1. Top: Drop Zone + clickable file picker
	dropZone := newDropZone(func() {
		fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				setNotice(fmt.Sprintf("파일 선택 오류: %v", err))
				return
			}
			if reader == nil {
				return
			}
			path := reader.URI().Path()
			_ = reader.Close()
			if path != "" {
				enqueuePaths([]string{path})
			}
		}, win)
		fd.Resize(fyne.NewSize(700, 480))
		fd.Show()
	})

	win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		paths := make([]string, 0, len(uris))
		for _, u := range uris {
			if u != nil && u.Path() != "" {
				paths = append(paths, u.Path())
			}
		}
		if len(paths) > 0 {
			enqueuePaths(paths)
		}
	})

	topBox := container.NewVBox(dropZone, noticeLabel, widget.NewSeparator())

	// 2. Center: File List + Status
	fileList = widget.NewList(
		func() int {
			return queue.Len()
		},
		func() fyne.CanvasObject {
			nameLbl := widget.NewLabel("filename.mp4")
			nameLbl.Truncation = fyne.TextTruncateEllipsis
			statusLbl := widget.NewLabel("대기")
			statusLbl.Alignment = fyne.TextAlignTrailing
			return container.NewBorder(nil, nil, nil, statusLbl, nameLbl)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			it, ok := queue.ItemAt(id)
			if !ok {
				return
			}
			row := obj.(*fyne.Container)
			// NewBorder(nil, nil, nil, right, center): Objects are [center, right]
			nameLbl := row.Objects[0].(*widget.Label)
			statusLbl := row.Objects[1].(*widget.Label)
			nameLbl.SetText(it.FileName)
			statusLbl.SetText(it.StatusText())
		},
	)

	// 3. Bottom Bar: Thread Selector + Cancel Button
	autoCount := config.AutoThreads(physCores)
	autoLabel := fmt.Sprintf("자동(%d)", autoCount)

	fixedChoices := config.ThreadChoices(physCores)
	options := make([]string, 0, len(fixedChoices)+1)
	options = append(options, autoLabel)
	for _, n := range fixedChoices {
		options = append(options, strconv.Itoa(n))
	}

	threadSelect := widget.NewSelect(options, func(selected string) {
		var cfgVal int
		if selected == autoLabel {
			cfgVal = 0
		} else {
			n, err := strconv.Atoi(selected)
			if err != nil {
				return
			}
			cfgVal = n
		}
		effective := config.EffectiveThreads(cfgVal, physCores)
		queue.SetThreads(effective)
		_ = config.Save(paths.ConfigFile, config.Config{Threads: cfgVal})
	})

	// Set initial selection without triggering redundant save
	if cfg.Threads <= 0 {
		threadSelect.Selected = autoLabel
	} else {
		eff := config.EffectiveThreads(cfg.Threads, physCores)
		selectedStr := strconv.Itoa(eff)
		found := false
		for _, opt := range options {
			if opt == selectedStr {
				found = true
				break
			}
		}
		if found {
			threadSelect.Selected = selectedStr
		} else {
			threadSelect.Selected = autoLabel
		}
	}

	threadHint := widget.NewLabel("(다음 파일부터 적용)")
	threadHint.Importance = widget.LowImportance

	cancelBtn = widget.NewButtonWithIcon("취소", theme.CancelIcon(), func() {
		queue.CancelCurrent()
	})
	cancelBtn.Disable()

	bottomBar := container.NewVBox(
		widget.NewSeparator(),
		container.NewHBox(
			widget.NewLabel("처리 스레드:"),
			threadSelect,
			threadHint,
			layout.NewSpacer(),
			cancelBtn,
		),
	)

	root := container.NewBorder(topBox, bottomBar, nil, nil, fileList)
	win.SetContent(container.NewPadded(root))

	return queue
}

// askOverwriteOnUIThread opens a confirmation dialog on the UI thread via fyne.Do
// and blocks the worker goroutine on a channel until the user responds (spec 7).
func askOverwriteOnUIThread(ctx context.Context, win fyne.Window, targetPath string, hasMoreInQueue bool) OverwriteChoice {
	ch := make(chan OverwriteChoice, 1)
	var once sync.Once
	send := func(c OverwriteChoice) {
		once.Do(func() {
			ch <- c
		})
	}

	fyne.Do(func() {
		msg := widget.NewLabel(fmt.Sprintf("이미 같은 이름의 자막 파일이 존재합니다:\n%s\n\n덮어쓸까요?", filepath.Base(targetPath)))
		msg.Wrapping = fyne.TextWrapWord

		var dlg dialog.Dialog
		choose := func(c OverwriteChoice) {
			send(c)
			if dlg != nil {
				dlg.Hide()
			}
		}

		var buttons []fyne.CanvasObject
		overwriteBtn := widget.NewButton("덮어쓰기", func() { choose(ChoiceOverwrite) })
		overwriteBtn.Importance = widget.HighImportance
		skipBtn := widget.NewButton("건너뛰기", func() { choose(ChoiceSkip) })

		if hasMoreInQueue {
			overwriteAllBtn := widget.NewButton("모두 덮어쓰기", func() { choose(ChoiceOverwriteAll) })
			skipAllBtn := widget.NewButton("모두 건너뛰기", func() { choose(ChoiceSkipAll) })
			buttons = []fyne.CanvasObject{overwriteBtn, overwriteAllBtn, skipBtn, skipAllBtn}
		} else {
			buttons = []fyne.CanvasObject{overwriteBtn, skipBtn}
		}

		content := container.NewVBox(
			msg,
			layout.NewSpacer(),
			container.NewHBox(layout.NewSpacer(), container.NewHBox(buttons...)),
		)

		dlg = dialog.NewCustomWithoutButtons("덮어쓰기 확인", content, win)
		dlg.SetOnClosed(func() {
			send(ChoiceSkip)
		})
		dlg.Show()
	})

	select {
	case c := <-ch:
		return c
	case <-ctx.Done():
		return ChoiceSkip
	}
}
