package oauth

import (
	"sync"
	"testing"
)

func TestStateStoreSetGet(t *testing.T) {
	stateStore.Set("key-1", "value-1")
	var got = stateStore.Get("key-1")
	if got != "value-1" {
		t.Errorf("expected value-1, got %q", got)
	}
}

func TestStateStoreGetIsOneShot(t *testing.T) {
	stateStore.Set("key-2", "value-2")
	if stateStore.Get("key-2") != "value-2" {
		t.Fatal("expected value on first get")
	}
	if got := stateStore.Get("key-2"); got != "" {
		t.Errorf("expected empty on second get, got %q", got)
	}
}

func TestStateStoreGetMissing(t *testing.T) {
	if got := stateStore.Get("missing-key"); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestStateStoreConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() {
			var key = string(rune('a' + i%26))
			stateStore.Set(key, "v")
			stateStore.Get(key)
		})
	}
	wg.Wait()
}
