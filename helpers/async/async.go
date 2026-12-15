package async

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"time"
)

var SkipError = errors.New("skip error")

func Collect[T any](ctx context.Context, maxWorker int, workLen int, work func(ctx context.Context, i int) (T, error)) ([]T, error) {
	if maxWorker == 0 {
		maxWorker = runtime.NumCPU()
	}
	if maxWorker > workLen {
		maxWorker = workLen
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var err error
	var results = make([]T, 0, workLen)
	var indexes = make(chan int, workLen)
	var workerCtx, cancel = context.WithCancel(ctx)
	defer cancel()
	for range maxWorker {
		wg.Go(func() {
			var ierr error
			for i := range indexes {
				select {
				case <-workerCtx.Done():
					mu.Lock()
					if err == nil {
						err = workerCtx.Err()
					}
					mu.Unlock()
					return
				default:
				}
				var result T
				if result, ierr = work(workerCtx, i); ierr != nil {
					if ierr == SkipError {
						continue
					}
					mu.Lock()
					if err == nil {
						err = ierr
						cancel()
					}
					mu.Unlock()
					continue
				}
				mu.Lock()
				results = append(results, result)
				mu.Unlock()
			}
		})
	}
	for i := range workLen {
		indexes <- i
	}
	close(indexes)
	wg.Wait()
	return results, err

}

func Work(ctx context.Context, maxWorker int, workLen int, work func(ctx context.Context, i int) error) error {
	if maxWorker == 0 {
		maxWorker = runtime.NumCPU()
	}
	if maxWorker > workLen {
		maxWorker = workLen
	}
	var err error
	var wg sync.WaitGroup
	var mu sync.Mutex
	var indexes = make(chan int, workLen)
	var workerCtx, cancel = context.WithCancel(ctx)
	defer cancel()
	for range maxWorker {
		wg.Go(func() {
			var ierr error
			for i := range indexes {
				select {
				case <-workerCtx.Done():
					mu.Lock()
					if err == nil {
						err = workerCtx.Err()
					}
					mu.Unlock()
					return
				default:
				}
				if ierr = work(workerCtx, i); ierr != nil {
					if ierr == SkipError {
						continue
					}
					mu.Lock()
					if err == nil {
						err = ierr
						cancel()
					}
					mu.Unlock()
					continue
				}
			}
		})
	}
	for i := range workLen {
		indexes <- i
	}
	close(indexes)
	wg.Wait()
	return err
}

type SerializedDebounceWorker[T any] struct {
	fn     func(T)
	jobs   chan T
	done   chan struct{}
	closed bool
	mu     sync.Mutex
	wg     sync.WaitGroup
}

func NewSerializedDebounceWorker[T any](fn func(T), delay time.Duration) *SerializedDebounceWorker[T] {
	var worker = &SerializedDebounceWorker[T]{
		fn:   fn,
		jobs: make(chan T, 1),
		done: make(chan struct{}),
	}
	worker.wg.Go(func() {
		var timer *time.Timer
		var timerC <-chan time.Time
		var arg T
		var hasArg bool
		for {
			select {
			case <-worker.done:
				if timer != nil {
					timer.Stop()
				}
				return
			case arg = <-worker.jobs:
				hasArg = true
				if timer != nil {
					timer.Stop()
				}
				timer = time.NewTimer(delay)
				timerC = timer.C
			case <-timerC:
				timerC = nil
				timer = nil
				if hasArg {
					fn(arg)
					hasArg = false
				}
			}
		}
	})
	return worker
}

func (w *SerializedDebounceWorker[T]) Do(arg T) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	select {
	case w.jobs <- arg:
	default:
		select {
		case <-w.jobs:
		default:
		}
		w.jobs <- arg
	}
	return true
}

func (w *SerializedDebounceWorker[T]) Close() {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.done)
	}
	w.mu.Unlock()
	w.wg.Wait()
}
