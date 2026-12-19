package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"srtrain/internal/asr"
	"srtrain/internal/config"
	"srtrain/internal/media"
	"srtrain/internal/pipeline"
	"srtrain/internal/subtitle"
)

type ItemState int

const (
	StatePending ItemState = iota
	StateProcessing
	StateDone
	StateFailed
	StateCanceled
	StateSkipped
)

// QueueItem represents one file row in the GUI list.
type QueueItem struct {
	InputPath    string
	FileName     string
	State        ItemState
	Progress     int // 0..100
	DominantLang string
	OutputPath   string
	UsedFallback bool
	ErrorMsg     string
}

// StatusText formats the right-hand status string shown in the file list (spec 8).
func (it QueueItem) StatusText() string {
	switch it.State {
	case StatePending:
		return "대기"
	case StateProcessing:
		return fmt.Sprintf("처리 중 %d%%", it.Progress)
	case StateDone:
		outLabel := filepath.Base(it.OutputPath)
		if it.UsedFallback {
			outLabel = it.OutputPath
		}
		if it.DominantLang != "" {
			return fmt.Sprintf("완료 · %s   %s", it.DominantLang, outLabel)
		}
		return fmt.Sprintf("완료   %s", outLabel)
	case StateFailed:
		if it.ErrorMsg != "" {
			return fmt.Sprintf("실패 · %s", it.ErrorMsg)
		}
		return "실패"
	case StateCanceled:
		return "취소됨"
	case StateSkipped:
		return "건너뜀"
	default:
		return ""
	}
}

type OverwriteChoice int

const (
	ChoiceOverwrite OverwriteChoice = iota
	ChoiceOverwriteAll
	ChoiceSkip
	ChoiceSkipAll
)

type OverwritePrompter func(targetPath string, hasMoreInQueue bool) OverwriteChoice

// QueueManager manages sequential background processing of dropped media files.
type QueueManager struct {
	mu           sync.Mutex
	items        []QueueItem
	nextIdx      int
	running      bool
	currentIdx   int
	currentStop  context.CancelFunc
	appCtx       context.Context
	appCancel    context.CancelFunc
	threads      int // resolved effective thread count for next file
	batchPolicy  *pipeline.OverwriteAction
	paths        config.Paths
	bins         media.Binaries
	onChange     func()
	promptChoice OverwritePrompter
}

func NewQueueManager(
	paths config.Paths,
	bins media.Binaries,
	initialThreads int,
	onChange func(),
	promptChoice OverwritePrompter,
) *QueueManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &QueueManager{
		currentIdx:   -1,
		appCtx:       ctx,
		appCancel:    cancel,
		threads:      initialThreads,
		paths:        paths,
		bins:         bins,
		onChange:     onChange,
		promptChoice: promptChoice,
	}
}

func (q *QueueManager) SetThreads(effectiveThreads int) {
	q.mu.Lock()
	q.threads = effectiveThreads
	q.mu.Unlock()
}

func (q *QueueManager) Enqueue(filePaths []string) {
	if len(filePaths) == 0 {
		return
	}

	q.mu.Lock()
	for _, p := range filePaths {
		q.items = append(q.items, QueueItem{
			InputPath: p,
			FileName:  filepath.Base(p),
			State:     StatePending,
		})
	}
	shouldStart := !q.running
	if shouldStart {
		q.running = true
		q.batchPolicy = nil
	}
	q.mu.Unlock()

	q.notify()

	if shouldStart {
		go q.workerLoop()
	}
}

func (q *QueueManager) CancelCurrent() {
	q.mu.Lock()
	cancel := q.currentStop
	q.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (q *QueueManager) Shutdown() {
	q.appCancel()
}

func (q *QueueManager) Snapshot() (items []QueueItem, isRunning bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	cp := make([]QueueItem, len(q.items))
	copy(cp, q.items)
	return cp, q.running
}

func (q *QueueManager) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

func (q *QueueManager) ItemAt(idx int) (QueueItem, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if idx < 0 || idx >= len(q.items) {
		return QueueItem{}, false
	}
	return q.items[idx], true
}

func (q *QueueManager) IsRunning() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running
}

func (q *QueueManager) workerLoop() {
	for {
		q.mu.Lock()
		if q.appCtx.Err() != nil || q.nextIdx >= len(q.items) {
			q.running = false
			q.currentIdx = -1
			q.currentStop = nil
			q.batchPolicy = nil
			q.mu.Unlock()
			q.notify()
			return
		}

		idx := q.nextIdx
		q.nextIdx++
		itemPath := q.items[idx].InputPath
		threads := q.threads
		fileCtx, fileCancel := context.WithCancel(q.appCtx)
		q.currentIdx = idx
		q.currentStop = fileCancel
		q.items[idx].State = StateProcessing
		q.items[idx].Progress = 0
		q.mu.Unlock()

		q.notify()

		lastPct := -1
		opts := pipeline.Options{
			Paths:         q.paths,
			Binaries:      q.bins,
			Threads:       threads,
			VADParams:     asr.DefaultVADParams(),
			SubtitleRules: subtitle.DefaultRules(),
			OnProgress: func(p float64) {
				pct := int(p * 100)
				if pct == lastPct {
					return
				}
				lastPct = pct
				q.mu.Lock()
				if idx < len(q.items) && q.items[idx].State == StateProcessing {
					q.items[idx].Progress = pct
				}
				q.mu.Unlock()
				q.notify()
			},
			OnOverwrite: func(targetPath string) pipeline.OverwriteAction {
				return q.resolveOverwrite(targetPath)
			},
		}

		res, err := pipeline.ProcessFile(fileCtx, itemPath, opts)
		fileCancel()

		q.mu.Lock()
		q.currentStop = nil
		if err != nil {
			if errors.Is(err, context.Canceled) {
				q.items[idx].State = StateCanceled
			} else {
				q.items[idx].State = StateFailed
				q.items[idx].ErrorMsg = err.Error()
			}
		} else if res.Skipped {
			q.items[idx].State = StateSkipped
			q.items[idx].OutputPath = res.OutputPath
		} else {
			q.items[idx].State = StateDone
			q.items[idx].Progress = 100
			q.items[idx].DominantLang = res.DominantLang
			q.items[idx].OutputPath = res.OutputPath
			q.items[idx].UsedFallback = res.UsedFallback
		}
		q.mu.Unlock()

		q.notify()
	}
}

func (q *QueueManager) resolveOverwrite(targetPath string) pipeline.OverwriteAction {
	q.mu.Lock()
	if q.batchPolicy != nil {
		action := *q.batchPolicy
		q.mu.Unlock()
		return action
	}
	hasMore := q.nextIdx < len(q.items)
	prompter := q.promptChoice
	q.mu.Unlock()

	if prompter == nil {
		return pipeline.OverwriteAllow
	}

	choice := prompter(targetPath, hasMore)
	switch choice {
	case ChoiceOverwriteAll:
		allow := pipeline.OverwriteAllow
		q.mu.Lock()
		q.batchPolicy = &allow
		q.mu.Unlock()
		return pipeline.OverwriteAllow
	case ChoiceSkip:
		return pipeline.OverwriteSkip
	case ChoiceSkipAll:
		skip := pipeline.OverwriteSkip
		q.mu.Lock()
		q.batchPolicy = &skip
		q.mu.Unlock()
		return pipeline.OverwriteSkip
	default:
		return pipeline.OverwriteAllow
	}
}

func (q *QueueManager) notify() {
	if q.onChange != nil {
		q.onChange()
	}
}
