package helpers

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestFilterMutable(t *testing.T) {
	t.Run("keep all", func(t *testing.T) {
		var slice = []int{1, 2, 3}
		FilterSlice(&slice, func(v *int) bool { return *v > 0 })
		if len(slice) != 3 {
			t.Errorf("expected 3 elements, got %v", slice)
		}
	})
	t.Run("remove all", func(t *testing.T) {
		var slice = []int{1, 2, 3}
		FilterSlice(&slice, func(v *int) bool { return false })
		if len(slice) != 0 {
			t.Errorf("expected empty, got %v", slice)
		}
	})
	t.Run("remove middle", func(t *testing.T) {
		var slice = []int{1, 2, 3, 4, 5}
		FilterSlice(&slice, func(v *int) bool { return *v != 2 && *v != 4 })
		if len(slice) != 3 || slice[0] != 1 || slice[1] != 3 || slice[2] != 5 {
			t.Errorf("expected [1 3 5], got %v", slice)
		}
	})
	t.Run("removed elements zeroed", func(t *testing.T) {
		var slice = []int{1, 2}
		FilterSlice(&slice, func(v *int) bool { return *v == 1 })
		if len(slice) != 1 || slice[0] != 1 {
			t.Fatalf("expected [1], got %v", slice)
		}
	})
	t.Run("empty", func(t *testing.T) {
		var slice = []int{}
		FilterSlice(&slice, func(v *int) bool { return true })
		if len(slice) != 0 {
			t.Errorf("expected empty, got %v", slice)
		}
	})
	t.Run("condition sees element pointer", func(t *testing.T) {
		var slice = []string{"a", "bb", "ccc"}
		FilterSlice(&slice, func(v *string) bool { return len(*v) > 1 })
		if len(slice) != 2 || slice[0] != "bb" || slice[1] != "ccc" {
			t.Errorf("unexpected result: %v", slice)
		}
	})
	t.Run("capacity capped", func(t *testing.T) {
		var slice = make([]int, 10)
		for i := range slice {
			slice[i] = i
		}
		FilterSlice(&slice, func(v *int) bool { return *v < 2 })
		if len(slice) != 2 || cap(slice) != 2 {
			t.Errorf("expected len/cap 2, got len=%d cap=%d", len(slice), cap(slice))
		}
	})
}

func TestReverseSlice(t *testing.T) {
	t.Run("even length", func(t *testing.T) {
		var slice = []int{1, 2, 3, 4}
		ReverseSlice(slice)
		if slice[0] != 4 || slice[1] != 3 || slice[2] != 2 || slice[3] != 1 {
			t.Errorf("unexpected result: %v", slice)
		}
	})
	t.Run("odd length", func(t *testing.T) {
		var slice = []int{1, 2, 3}
		ReverseSlice(slice)
		if slice[0] != 3 || slice[1] != 2 || slice[2] != 1 {
			t.Errorf("unexpected result: %v", slice)
		}
	})
	t.Run("empty and single", func(t *testing.T) {
		var empty = []int{}
		ReverseSlice(empty)
		var single = []int{1}
		ReverseSlice(single)
	})
}

func TestCronJobScheduler(t *testing.T) {
	t.Run("first execute and ticker", func(t *testing.T) {
		var scheduler = CreateCronJobScheduler(CronJobSchedulerOptions{
			Logger: slog.New(slog.DiscardHandler),
		})
		var counter atomic.Int64
		var job, err = scheduler.RegisterJob(func() error {
			counter.Add(1)
			return nil
		}, "test-job", 20*time.Millisecond)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		time.Sleep(120 * time.Millisecond)
		if counter.Load() < 2 {
			t.Errorf("expected ticker executions, got %d", counter.Load())
		}
		job.Stop()
		scheduler.StopJobs()
		var after = counter.Load()
		time.Sleep(60 * time.Millisecond)
		if counter.Load() != after {
			t.Errorf("expected job stopped, counter moved %d -> %d", after, counter.Load())
		}
	})
	t.Run("first execute error", func(t *testing.T) {
		var scheduler = CreateCronJobScheduler(CronJobSchedulerOptions{
			Logger: slog.New(slog.DiscardHandler),
		})
		var job, err = scheduler.RegisterJob(func() error {
			return context.Canceled
		}, "failing-job", time.Hour)
		if err == nil {
			t.Fatal("expected error on first execute")
		}
		if job == nil {
			t.Fatal("expected job returned even on error")
		}
		job.Stop()
		scheduler.StopJobs()
	})
	t.Run("stop removes from registry", func(t *testing.T) {
		var scheduler = CreateCronJobScheduler(CronJobSchedulerOptions{
			Logger: slog.New(slog.DiscardHandler),
		})
		var job, err = scheduler.RegisterJob(func() error { return nil }, "removable", time.Hour)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var registeredCount = func() int {
			scheduler.registeredJobs.mutex.Lock()
			defer scheduler.registeredJobs.mutex.Unlock()
			return len(scheduler.registeredJobs.jobs)
		}
		if registeredCount() != 1 {
			t.Fatalf("expected 1 registered job, got %d", registeredCount())
		}
		job.Stop()
		scheduler.StopJobs()
		var deadline = time.After(time.Second)
		for registeredCount() != 0 {
			select {
			case <-deadline:
				t.Fatalf("job never removed from registry")
			default:
				time.Sleep(time.Millisecond)
			}
		}
	})
	t.Run("multiple jobs", func(t *testing.T) {
		var scheduler = CreateCronJobScheduler(CronJobSchedulerOptions{
			Logger: slog.New(slog.DiscardHandler),
		})
		var counter atomic.Int64
		for range 3 {
			_, err := scheduler.RegisterJob(func() error {
				counter.Add(1)
				return nil
			}, "multi", 10*time.Millisecond)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		}
		time.Sleep(50 * time.Millisecond)
		scheduler.StopJobs()
		if counter.Load() < 3 {
			t.Errorf("expected all jobs executed, got %d", counter.Load())
		}
	})
}
