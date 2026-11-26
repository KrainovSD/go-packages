package app

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoNeverBlocks(t *testing.T) {
	var bg = NewBackgroundWorker(1, nil, nil)
	defer bg.Stop()
	var start = time.Now()
	for range 100 {
		bg.Do(context.Background(), func(ctx context.Context) {
			time.Sleep(20 * time.Millisecond)
		}, time.Second)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Do blocked on full queue: %v", elapsed)
	}
}

func TestFIFOOrder(t *testing.T) {
	var mu sync.Mutex
	var order []int
	var bg = NewBackgroundWorker(1, nil, nil)
	for i := range 500 {
		bg.Do(context.Background(), func(ctx context.Context) {
			mu.Lock()
			order = append(order, i)
			mu.Unlock()
		}, time.Second)
	}
	bg.Stop()
	if !slices.IsSorted(order) {
		t.Fatalf("FIFO order violated: %v", order)
	}
}

func TestStopDrainsPending(t *testing.T) {
	var counter atomic.Int64
	var bg = NewBackgroundWorker(1, nil, nil)
	for range 50 {
		bg.Do(context.Background(), func(ctx context.Context) {
			time.Sleep(5 * time.Millisecond)
			counter.Add(1)
		}, time.Second)
	}
	bg.Stop()
	if counter.Load() != 50 {
		t.Fatalf("graceful drain failed: executed %d/50", counter.Load())
	}
}

func TestConcurrentDoStop(t *testing.T) {
	var accepted atomic.Int64
	var executed atomic.Int64
	for range 20 {
		var bg = NewBackgroundWorker(2, nil, nil)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				for range 200 {
					if bg.Do(context.Background(), func(ctx context.Context) {
						executed.Add(1)
					}, time.Second) {
						accepted.Add(1)
					}
				}
			})
		}
		wg.Go(func() {
			time.Sleep(time.Millisecond)
			bg.Stop()
		})
		wg.Wait()
	}
	if executed.Load() != accepted.Load() {
		t.Fatalf("lost tasks: executed %d, accepted %d", executed.Load(), accepted.Load())
	}
}

func TestDoAfterStopRejected(t *testing.T) {
	var bg = NewBackgroundWorker(2, nil, nil)
	bg.Stop()
	if bg.Do(context.Background(), func(ctx context.Context) {}, time.Second) {
		t.Fatal("Do accepted task after Stop")
	}
	bg.Stop()
}
