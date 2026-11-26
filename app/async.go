package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

const workerQueueFactor = 3

type backgroundTask struct {
	Fn      func(ctx context.Context)
	Ctx     context.Context
	Timeout time.Duration
}

type BackgroundWorker struct {
	tasks    chan backgroundTask
	pending  []backgroundTask
	notify   chan struct{}
	done     chan struct{}
	dispatch sync.WaitGroup
	workers  sync.WaitGroup
	stopOnce sync.Once
	onPanic  func(err error, stack []byte, original any)
	mu       sync.Mutex
	stopped  bool
	logger   *slog.Logger
}

func NewBackgroundWorker(workers int, onPanic func(err error, stack []byte, original any), logger *slog.Logger) *BackgroundWorker {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level:     slog.LevelInfo,
			AddSource: false,
		}))
	}
	if workers < 1 {
		workers = runtime.NumCPU()
	}
	var bg = &BackgroundWorker{
		tasks:   make(chan backgroundTask, workers*workerQueueFactor),
		notify:  make(chan struct{}, 1),
		done:    make(chan struct{}),
		onPanic: onPanic,
		logger:  logger,
	}
	for range workers {
		bg.workers.Go(func() {
			for task := range bg.tasks {
				bg.run(task)
			}
		})
	}
	bg.dispatch.Go(bg.dispatchLoop)
	return bg
}

func (bg *BackgroundWorker) handlePanic(value any) {
	var stack = debug.Stack()
	var err error
	switch e := value.(type) {
	case error:
		err = e
	case string:
		err = errors.New(e)
	default:
		err = fmt.Errorf("%v", e)
	}
	if bg.onPanic != nil {
		bg.onPanic(err, stack, value)
	} else {
		bg.logger.LogAttrs(context.Background(), slog.LevelError, "BGWORKER PANIC", slog.String("err", err.Error()), slog.String("stack", string(stack)))
	}
}

func (bg *BackgroundWorker) run(task backgroundTask) {
	defer func() {
		if value := recover(); value != nil {
			bg.handlePanic(value)
		}
	}()
	var ctx = context.WithoutCancel(task.Ctx)
	var timeout = 5 * time.Minute
	if task.Timeout != 0 {
		timeout = task.Timeout
	}
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, timeout)
	defer cancel()
	task.Fn(ctx)
}

func (bg *BackgroundWorker) dispatchLoop() {
	for {
		bg.mu.Lock()
		for len(bg.pending) > 0 {
			var task = bg.pending[0]
			bg.pending[0] = backgroundTask{}
			bg.pending = bg.pending[1:]
			bg.mu.Unlock()
			bg.tasks <- task
			bg.mu.Lock()
		}
		bg.pending = nil
		var stop = bg.stopped
		bg.mu.Unlock()
		if stop {
			return
		}
		select {
		case <-bg.notify:
		case <-bg.done:
		}
	}
}

func (bg *BackgroundWorker) Stop() {
	bg.stopOnce.Do(func() {
		bg.mu.Lock()
		bg.stopped = true
		close(bg.done)
		bg.mu.Unlock()
		bg.dispatch.Wait()
		close(bg.tasks)
	})
	bg.workers.Wait()
}

// Send task to limited queue
func (bg *BackgroundWorker) Do(ctx context.Context, fn func(ctx context.Context), timeout time.Duration) bool {
	bg.mu.Lock()
	if bg.stopped {
		bg.mu.Unlock()
		return false
	}
	bg.pending = append(bg.pending, backgroundTask{
		Ctx:     ctx,
		Fn:      fn,
		Timeout: timeout,
	})
	bg.mu.Unlock()
	select {
	case bg.notify <- struct{}{}:
	default:
	}
	return true
}

// Send task to immediately execute
func (bg *BackgroundWorker) Go(fn func()) {
	bg.workers.Go(func() {
		defer func() {
			if value := recover(); value != nil {
				bg.handlePanic(value)
			}
		}()
		fn()
	})
}
