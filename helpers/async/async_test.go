package async

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCollect(t *testing.T) {
	t.Run("collect all", func(t *testing.T) {
		var results, err = Collect(context.Background(), 4, 50, func(ctx context.Context, i int) (int, error) {
			return i * 2, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 50 {
			t.Fatalf("expected 50 results, got %d", len(results))
		}
		var sum = 0
		for _, r := range results {
			sum += r
		}
		if sum != 2450 {
			t.Errorf("expected sum 2450, got %d", sum)
		}
	})

	t.Run("zero workers uses cpu count", func(t *testing.T) {
		var results, err = Collect(context.Background(), 0, 5, func(ctx context.Context, i int) (int, error) {
			return i, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 5 {
			t.Errorf("expected 5 results, got %d", len(results))
		}
	})

	t.Run("workers capped by work length", func(t *testing.T) {
		var mu sync.Mutex
		var maxConcurrent = 0
		var concurrent = 0
		var results, err = Collect(context.Background(), 10, 3, func(ctx context.Context, i int) (int, error) {
			mu.Lock()
			concurrent++
			if concurrent > maxConcurrent {
				maxConcurrent = concurrent
			}
			mu.Unlock()
			time.Sleep(time.Millisecond)
			mu.Lock()
			concurrent--
			mu.Unlock()
			return i, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 3 {
			t.Errorf("expected 3 results, got %d", len(results))
		}
		if maxConcurrent > 3 {
			t.Errorf("expected max 3 concurrent, got %d", maxConcurrent)
		}
	})

	t.Run("skip error filtered", func(t *testing.T) {
		var results, err = Collect(context.Background(), 4, 10, func(ctx context.Context, i int) (int, error) {
			if i%2 == 0 {
				return 0, SkipError
			}
			return i, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 5 {
			t.Errorf("expected 5 results, got %d", len(results))
		}
	})

	t.Run("empty work", func(t *testing.T) {
		var results, err = Collect(context.Background(), 2, 0, func(ctx context.Context, i int) (int, error) {
			return i, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 0 {
			t.Errorf("expected no results, got %d", len(results))
		}
	})

	t.Run("canceled context stops work", func(t *testing.T) {
		var ctx, cancel = context.WithCancel(context.Background())
		cancel()
		var executed atomic.Int64
		var results, err = Collect(ctx, 4, 100, func(ctx context.Context, i int) (int, error) {
			executed.Add(1)
			return i, nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got %v", err)
		}
		if executed.Load() != 0 {
			t.Errorf("expected no work on canceled ctx, got %d", executed.Load())
		}
		if len(results) != 0 {
			t.Errorf("expected no results, got %d", len(results))
		}
	})

	t.Run("mid-flight cancellation returns error", func(t *testing.T) {
		var ctx, cancel = context.WithCancel(context.Background())
		defer cancel()
		var executed atomic.Int64
		var _, err = Collect(ctx, 1, 100, func(ctx context.Context, i int) (int, error) {
			executed.Add(1)
			if i == 0 {
				cancel()
			}
			return i, nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got %v", err)
		}
		if executed.Load() >= 100 {
			t.Errorf("expected early stop, got %d executed", executed.Load())
		}
	})

	t.Run("error returned", func(t *testing.T) {
		var expected = errors.New("work failed")
		var _, err = Collect(context.Background(), 2, 10, func(ctx context.Context, i int) (int, error) {
			if i == 3 {
				return 0, expected
			}
			return i, nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if !errors.Is(err, expected) {
			t.Errorf("expected work failed, got %v", err)
		}
	})

	t.Run("results kept on error", func(t *testing.T) {
		var results, err = Collect(context.Background(), 2, 10, func(ctx context.Context, i int) (int, error) {
			if i == 5 {
				return 0, errors.New("boom")
			}
			return i, nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if len(results) == 0 {
			t.Error("expected results collected before error")
		}
	})

	t.Run("error cancels remaining work", func(t *testing.T) {
		var executed atomic.Int64
		var _, err = Collect(context.Background(), 4, 1000, func(ctx context.Context, i int) (int, error) {
			executed.Add(1)
			if i == 0 {
				return 0, errors.New("boom")
			}
			time.Sleep(time.Millisecond)
			return i, nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if executed.Load() >= 1000 {
			t.Errorf("expected early cancel, all %d executed", executed.Load())
		}
	})
}

func TestWork(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var executed atomic.Int64
		var err = Work(context.Background(), 4, 20, func(ctx context.Context, i int) error {
			executed.Add(1)
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if executed.Load() != 20 {
			t.Errorf("expected 20 executions, got %d", executed.Load())
		}
	})

	t.Run("zero workers uses cpu count", func(t *testing.T) {
		var executed atomic.Int64
		var err = Work(context.Background(), 0, 5, func(ctx context.Context, i int) error {
			executed.Add(1)
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if executed.Load() != 5 {
			t.Errorf("expected 5 executions, got %d", executed.Load())
		}
	})

	t.Run("worker limit", func(t *testing.T) {
		var mu sync.Mutex
		var maxConcurrent = 0
		var concurrent = 0
		var err = Work(context.Background(), 3, 30, func(ctx context.Context, i int) error {
			mu.Lock()
			concurrent++
			if concurrent > maxConcurrent {
				maxConcurrent = concurrent
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			concurrent--
			mu.Unlock()
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if maxConcurrent > 3 {
			t.Errorf("expected max 3 workers, got %d", maxConcurrent)
		}
	})

	t.Run("skip error filtered", func(t *testing.T) {
		var executed atomic.Int64
		var err = Work(context.Background(), 4, 10, func(ctx context.Context, i int) error {
			if i%2 == 0 {
				return SkipError
			}
			executed.Add(1)
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if executed.Load() != 5 {
			t.Errorf("expected 5 executions, got %d", executed.Load())
		}
	})

	t.Run("empty work", func(t *testing.T) {
		var err = Work(context.Background(), 2, 0, func(ctx context.Context, i int) error {
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("canceled context stops work", func(t *testing.T) {
		var ctx, cancel = context.WithCancel(context.Background())
		cancel()
		var executed atomic.Int64
		var err = Work(ctx, 4, 100, func(ctx context.Context, i int) error {
			executed.Add(1)
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got %v", err)
		}
		if executed.Load() != 0 {
			t.Errorf("expected no work on canceled ctx, got %d", executed.Load())
		}
	})

	t.Run("mid-flight cancellation returns error", func(t *testing.T) {
		var ctx, cancel = context.WithCancel(context.Background())
		defer cancel()
		var executed atomic.Int64
		var err = Work(ctx, 1, 100, func(ctx context.Context, i int) error {
			executed.Add(1)
			if i == 0 {
				cancel()
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got %v", err)
		}
		if executed.Load() >= 100 {
			t.Errorf("expected early stop, got %d executed", executed.Load())
		}
	})

	t.Run("error returned", func(t *testing.T) {
		var expected = errors.New("work failed")
		var err = Work(context.Background(), 2, 10, func(ctx context.Context, i int) error {
			if i == 7 {
				return expected
			}
			return nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if !errors.Is(err, expected) {
			t.Errorf("expected work failed, got %v", err)
		}
	})

	t.Run("error cancels remaining work", func(t *testing.T) {
		var executed atomic.Int64
		var err = Work(context.Background(), 4, 1000, func(ctx context.Context, i int) error {
			executed.Add(1)
			if i == 0 {
				return errors.New("boom")
			}
			time.Sleep(time.Millisecond)
			return nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if executed.Load() >= 1000 {
			t.Errorf("expected early cancel, all %d executed", executed.Load())
		}
	})
}

func TestSerializedDebounceWorker(t *testing.T) {
	t.Run("correct", func(t *testing.T) {
		var counter atomic.Int32
		var worker = NewSerializedDebounceWorker(func(i int) {
			counter.Add(int32(i))
		}, 100*time.Millisecond)
		for i := range 100 {
			worker.Do(i)
		}
		time.Sleep(200 * time.Millisecond)
		for i := range 100 {
			worker.Do(i)
		}
		worker.Close()
		if counter.Load() != 99 {
			t.Errorf("expected counter is 99")
		}
	})
}

func TestSerializedDebounceWorkerConcurrentDoClose(t *testing.T) {
	var worker = NewSerializedDebounceWorker(func(int) {}, time.Millisecond)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for j := range 2000 {
				worker.Do(j)
			}
		})
	}
	wg.Wait()
	var done = make(chan struct{})
	go func() { worker.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close hung: Do drain race")
	}
}
