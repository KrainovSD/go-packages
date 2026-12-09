package helpers

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestKeyedMutexSameKeyMutualExclusion(t *testing.T) {
	var km = NewKeyedMutex[string]()
	var inSection atomic.Int32
	var violated atomic.Bool
	var wg sync.WaitGroup
	for range 1024 {
		wg.Go(func() {
			km.Lock("room-1")
			if inSection.Add(1) != 1 {
				violated.Store(true)
			}
			time.Sleep(100 * time.Microsecond)
			inSection.Add(-1)
			km.Unlock("room-1")
		})
	}
	wg.Wait()
	if violated.Load() {
		t.Error("expected no concurrent entries into critical section")
	}
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexDifferentKeysNotBlocked(t *testing.T) {
	var km = NewKeyedMutex[int]()
	km.Lock(1)
	var locked = make(chan struct{})
	go func() {
		km.Lock(2)
		close(locked)
	}()
	select {
	case <-locked:
	case <-time.After(time.Second):
		t.Fatal("lock of key 2 is blocked by held lock of key 1")
	}
	km.Unlock(2)
	km.Unlock(1)
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexWaiterKeepsEntryAlive(t *testing.T) {
	var km = NewKeyedMutex[string]()
	km.Lock("doc-1")
	var acquired = make(chan struct{})
	go func() {
		km.Lock("doc-1")
		km.Unlock("doc-1")
		close(acquired)
	}()
	var deadline = time.After(time.Second)
	for {
		km.mu.Lock()
		var raw, ok = km.mus["doc-1"]
		var used int
		if ok {
			used = raw.used
		}
		km.mu.Unlock()
		if used == 2 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("waiter did not register within deadline")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	km.Unlock("doc-1")
	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("waiter did not acquire after unlock")
	}
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexSequentialReuse(t *testing.T) {
	var km = NewKeyedMutex[string]()
	for i := range 100 {
		var key = fmt.Sprintf("key-%d", i%5)
		km.Lock(key)
		if len(km.mus) != 1 {
			t.Errorf("expected 1 entry while locked, got %d", len(km.mus))
		}
		km.Unlock(key)
	}
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexConcurrentMixedKeys(t *testing.T) {
	var km = NewKeyedMutex[int]()
	var inSection [4]atomic.Int32
	var violated atomic.Bool
	var wg sync.WaitGroup
	for i := range 512 {
		wg.Go(func() {
			for j := range 300 {
				var key = (i + j) % 4
				km.Lock(key)
				if inSection[key].Add(1) != 1 {
					violated.Store(true)
				}
				inSection[key].Add(-1)
				km.Unlock(key)
			}
		})
	}
	wg.Wait()
	if violated.Load() {
		t.Error("expected no concurrent entries into critical section of same key")
	}
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexUnlockMissingKeyPanics(t *testing.T) {
	var km = NewKeyedMutex[string]()
	defer func() {
		if recover() == nil {
			t.Error("expected panic on unlock of missing key")
		}
	}()
	km.Unlock("missing")
}

func TestKeyedMutexTryLockAcquiresFreeKey(t *testing.T) {
	var km = NewKeyedMutex[string]()
	if !km.TryLock("doc-1") {
		t.Fatal("expected TryLock to succeed on free key")
	}
	if len(km.mus) != 1 {
		t.Errorf("expected 1 entry while locked, got %d", len(km.mus))
	}
	km.Unlock("doc-1")
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexTryLockFailsOnHeldKey(t *testing.T) {
	var km = NewKeyedMutex[string]()
	km.Lock("doc-1")
	var done = make(chan bool)
	go func() {
		done <- km.TryLock("doc-1")
	}()
	select {
	case locked := <-done:
		if locked {
			t.Error("expected TryLock to fail on key held via Lock")
		}
	case <-time.After(time.Second):
		t.Fatal("TryLock blocked on a key held via Lock")
	}
	km.Unlock("doc-1")
}

func TestKeyedMutexTryLockFailsOnTryLockHeldKey(t *testing.T) {
	var km = NewKeyedMutex[string]()
	if !km.TryLock("doc-1") {
		t.Fatal("expected first TryLock to succeed")
	}
	var done = make(chan bool)
	go func() {
		done <- km.TryLock("doc-1")
	}()
	select {
	case locked := <-done:
		if locked {
			t.Error("expected second TryLock to fail while key is held via TryLock")
		}
	case <-time.After(time.Second):
		t.Fatal("TryLock blocked on a key held via TryLock")
	}
	km.Unlock("doc-1")
	if !km.TryLock("doc-1") {
		t.Error("expected TryLock to succeed after unlock")
	}
	km.Unlock("doc-1")
}

func TestKeyedMutexTryLockUnlockReleasesPlainLock(t *testing.T) {
	var km = NewKeyedMutex[string]()
	if !km.TryLock("doc-1") {
		t.Fatal("expected TryLock to succeed")
	}
	var acquired = make(chan struct{})
	go func() {
		km.Lock("doc-1")
		close(acquired)
	}()
	km.Unlock("doc-1")
	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("Lock did not acquire after TryLock holder unlocked")
	}
	km.Unlock("doc-1")
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexConcurrentTryLockMutualExclusion(t *testing.T) {
	var km = NewKeyedMutex[int]()
	var inSection [4]atomic.Int32
	var violated atomic.Bool
	var tryLocked atomic.Int32
	var wg sync.WaitGroup
	for range 512 {
		wg.Go(func() {
			for j := range 50 {
				var key = j % 4
				if km.TryLock(key) {
					tryLocked.Add(1)
					if inSection[key].Add(1) != 1 {
						violated.Store(true)
					}
					inSection[key].Add(-1)
					km.Unlock(key)
				}
			}
		})
	}
	wg.Wait()
	if violated.Load() {
		t.Error("expected no concurrent entries into critical section of same key")
	}
	if tryLocked.Load() == 0 {
		t.Error("expected TryLock to succeed at least once")
	}
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}

func TestKeyedMutexMixedLockTryLock(t *testing.T) {
	var km = NewKeyedMutex[int]()
	var inSection [4]atomic.Int32
	var violated atomic.Bool
	var wg sync.WaitGroup
	for i := range 256 {
		wg.Go(func() {
			for j := range 100 {
				var key = (i + j) % 4
				if i%2 == 0 {
					km.Lock(key)
				} else if !km.TryLock(key) {
					continue
				}
				if inSection[key].Add(1) != 1 {
					violated.Store(true)
				}
				inSection[key].Add(-1)
				km.Unlock(key)
			}
		})
	}
	wg.Wait()
	if violated.Load() {
		t.Error("expected no concurrent entries into critical section of same key")
	}
	if len(km.mus) != 0 {
		t.Errorf("expected empty mutexes map, got %d entries", len(km.mus))
	}
}
