package pool

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewValidation(t *testing.T) {
	var f = &factory{}
	var tests = []struct {
		name string
		opts PoolOptions[int]
	}{
		{"nil new", PoolOptions[int]{Close: f.closeElem, ScanDuration: time.Hour}},
		{"nil close", PoolOptions[int]{New: f.newElem, ScanDuration: time.Hour}},
		{"negative scan", PoolOptions[int]{New: f.newElem, Close: f.closeElem, ScanDuration: -time.Second}},
		{"max below min", PoolOptions[int]{MinSize: 5, MaxSize: 2, New: f.newElem, Close: f.closeElem, ScanDuration: time.Hour}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var p *Pool[int]
			var err error
			if p, err = New(tc.opts); err == nil {
				p.Close()
				t.Fatal("expected error, got pool")
			}
		})
	}
}

func TestNewDefaults(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 0, 0, 0, nil, nil)
	defer p.Close()
	if p.minSize != uint64(runtime.NumCPU()) {
		t.Errorf("minSize = %d, want %d", p.minSize, runtime.NumCPU())
	}
	if p.maxSize != p.minSize*3 {
		t.Errorf("maxSize = %d, want %d", p.maxSize, p.minSize*3)
	}
	if p.scanDuration != 30*time.Second {
		t.Errorf("scanDuration = %v, want 30s", p.scanDuration)
	}
	if poolLen(p) != int(p.minSize) {
		t.Errorf("pool length = %d, want %d", poolLen(p), p.minSize)
	}
	if liveOf(p) != p.minSize {
		t.Errorf("live = %d, want %d", liveOf(p), p.minSize)
	}
}

func TestNewPartialCreateFailure(t *testing.T) {
	var f = &factory{}
	var calls atomic.Int32
	var p *Pool[int]
	var err error
	if p, err = New(PoolOptions[int]{
		MinSize: 3,
		New: func() (*int, error) {
			if calls.Add(1) > 2 {
				return nil, errTestCreate
			}
			return f.newElem()
		},
		Close:        f.closeElem,
		ScanDuration: time.Hour,
	}); err == nil {
		p.Close()
		t.Fatal("expected error, got pool")
	}
	if !errors.Is(err, errTestCreate) {
		t.Fatalf("err = %v, want wrapped errTestCreate", err)
	}
	var ids = f.closedIDs()
	if len(ids) != 2 {
		t.Fatalf("closed %d created elements, want 2", len(ids))
	}
}

func TestGetLIFOAndCreate(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 8, time.Hour, nil, nil)
	var first = mustGet(t, p)
	var second = mustGet(t, p)
	var third = mustGet(t, p)
	var fourth = mustGet(t, p)
	if first == second || third == fourth || first == third {
		t.Fatal("elements not distinct")
	}
	if liveOf(p) != 4 {
		t.Fatalf("live = %d, want 4 after creating beyond min", liveOf(p))
	}
	p.Put(fourth)
	p.Put(third)
	p.Put(second)
	p.Put(first)
	if got := mustGet(t, p); got != first {
		t.Fatal("lifo order broken: want last put returned first")
	}
	if got := mustGet(t, p); got != second {
		t.Fatal("lifo order broken")
	}
	p.Put(second)
	p.Put(first)
	if liveOf(p) != 4 {
		t.Fatalf("live = %d, want 4", liveOf(p))
	}
	if poolLen(p) != 4 {
		t.Fatalf("pool length = %d, want 4", poolLen(p))
	}
	p.Close()
	f.leakCheck(t)
}

func TestGetAfterClose(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 4, time.Hour, nil, nil)
	p.Close()
	var err error
	if _, err = p.Get(); !errors.Is(err, ErrPoolClosed) {
		t.Fatalf("err = %v, want ErrPoolClosed", err)
	}
}

func TestCloseDestroysFreeAndIdempotent(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 4, time.Hour, nil, nil)
	p.Close()
	p.Close()
	var ids = f.closedIDs()
	if len(ids) != 2 {
		t.Fatalf("closed %d elements, want 2", len(ids))
	}
}

func TestCloseDrainsOutstanding(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 4, time.Hour, nil, nil)
	var e1 = mustGet(t, p)
	var done = make(chan struct{})
	go func() {
		p.Close()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("close returned while element outstanding")
	case <-time.After(100 * time.Millisecond):
	}
	p.Put(e1)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("close did not finish after put")
	}
	var ids = f.closedIDs()
	if len(ids) != 1 || ids[*e1] != 1 {
		t.Fatalf("closed = %v, want only outstanding element", ids)
	}
	if poolLen(p) != 0 {
		t.Fatal("element stored in pool after close")
	}
	var err error
	if _, err = p.Get(); !errors.Is(err, ErrPoolClosed) {
		t.Fatalf("get after close err = %v, want ErrPoolClosed", err)
	}
}

func TestCloseDuringActivity(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 8, time.Hour, nil, nil)
	var wg sync.WaitGroup
	var stop atomic.Bool
	for range 20 {
		wg.Go(func() {
			for !stop.Load() {
				var e, err = p.Get()
				if err != nil {
					return
				}
				p.Put(e)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	p.Close()
	stop.Store(true)
	wg.Wait()
	f.leakCheck(t)
}

func TestConcurrentStress(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 6, time.Hour, nil, nil)
	var wg sync.WaitGroup
	var cur atomic.Int64
	var peak atomic.Int64
	for range 40 {
		wg.Go(func() {
			for range 100 {
				var e, err = p.Get()
				if err != nil {
					t.Errorf("get: %v", err)
					return
				}
				var c = cur.Add(1)
				for {
					var old = peak.Load()
					if c <= old || peak.CompareAndSwap(old, c) {
						break
					}
				}
				cur.Add(-1)
				p.Put(e)
			}
		})
	}
	wg.Wait()
	if peak.Load() > 6 {
		t.Errorf("peak concurrent = %d, want <= max 6", peak.Load())
	}
	var lv = liveOf(p)
	if lv < 2 || lv > 6 {
		t.Errorf("live = %d, want in [min 2, max 6]", lv)
	}
	if poolLen(p) != int(lv) {
		t.Errorf("pool length = %d, want %d (all live elements free)", poolLen(p), lv)
	}
	p.Close()
	f.leakCheck(t)
}

func TestClearNoWeight(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 8, time.Hour, nil, nil)
	var first = mustGet(t, p)
	var second = mustGet(t, p)
	var third = mustGet(t, p)
	var fourth = mustGet(t, p)
	p.Put(third)
	p.Put(fourth)
	ageAll(p)
	p.clear()
	if liveOf(p) != 2 {
		t.Fatalf("live = %d, want 2 (excess counted with in-use)", liveOf(p))
	}
	if poolLen(p) != 0 {
		t.Fatalf("pool length = %d, want 0", poolLen(p))
	}
	var ids = f.closedIDs()
	if len(ids) != 2 || ids[*third] != 1 || ids[*fourth] != 1 {
		t.Fatalf("closed = %v, want stale extras third and fourth", ids)
	}
	p.Put(first)
	p.Put(second)
	p.Close()
	f.leakCheck(t)
}

func TestClearFloorRespected(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 4, time.Hour, nil, nil)
	ageAll(p)
	p.clear()
	if poolLen(p) != 2 {
		t.Fatalf("pool length = %d, want 2 (floor)", poolLen(p))
	}
	if liveOf(p) != 2 {
		t.Fatalf("live = %d, want 2", liveOf(p))
	}
	if len(f.closedIDs()) != 0 {
		t.Fatal("floor elements destroyed")
	}
	p.Close()
	f.leakCheck(t)
}

func TestClearNoStale(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 8, time.Hour, nil, nil)
	var first = mustGet(t, p)
	var second = mustGet(t, p)
	var third = mustGet(t, p)
	p.Put(first)
	p.Put(second)
	p.Put(third)
	p.clear()
	if poolLen(p) != 3 {
		t.Fatalf("pool length = %d, want 3", poolLen(p))
	}
	if liveOf(p) != 3 {
		t.Fatalf("live = %d, want 3", liveOf(p))
	}
	if len(f.closedIDs()) != 0 {
		t.Fatal("fresh elements destroyed")
	}
	p.Close()
	f.leakCheck(t)
}

func TestClearWeightSortKillLight(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 8, time.Hour, func(e *int) uint64 { return uint64(*e) }, nil)
	var first = mustGet(t, p)
	var second = mustGet(t, p)
	var third = mustGet(t, p)
	var fourth = mustGet(t, p)
	p.Put(third)
	p.Put(fourth)
	p.Put(second)
	p.Put(first)
	ageAll(p)
	p.clear()
	var ids = f.closedIDs()
	if len(ids) != 2 || ids[*first] != 1 || ids[*second] != 1 {
		t.Fatalf("closed = %v, want lightest elements destroyed", ids)
	}
	p.mu.Lock()
	var w0 = p.pool[0].weight
	var w1 = p.pool[1].weight
	p.mu.Unlock()
	if w0 != 3 || w1 != 4 {
		t.Fatalf("pool weights = [%d, %d], want [3, 4] ascending", w0, w1)
	}
	var heavy = mustGet(t, p)
	if *heavy != 4 {
		t.Fatalf("got id %d, want 4 (heaviest first via lifo)", *heavy)
	}
	var mid = mustGet(t, p)
	if *mid != 3 {
		t.Fatalf("got id %d, want 3", *mid)
	}
	p.Put(heavy)
	p.Put(mid)
	p.Close()
	f.leakCheck(t)
}

func TestClearCapExcessByFree(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 2, 8, time.Hour, nil, nil)
	var held = make([]*int, 0, 5)
	for range 5 {
		held = append(held, mustGet(t, p))
	}
	p.Put(held[3])
	p.Put(held[4])
	ageAll(p)
	p.clear()
	if liveOf(p) != 3 {
		t.Fatalf("live = %d, want 3 (excess capped by free list)", liveOf(p))
	}
	if poolLen(p) != 0 {
		t.Fatalf("pool length = %d, want 0", poolLen(p))
	}
	var ids = f.closedIDs()
	if len(ids) != 2 || ids[*held[3]] != 1 || ids[*held[4]] != 1 {
		t.Fatalf("closed = %v, want free stale elements", ids)
	}
	for _, e := range held[:3] {
		p.Put(e)
	}
	p.Close()
	f.leakCheck(t)
}

func TestOnCloseError(t *testing.T) {
	var f = &factory{}
	f.closeErr = errTestClose
	var mu sync.Mutex
	type record struct {
		e   *int
		err error
	}
	var recorded []record
	var p = testPool(t, f, 1, 4, time.Hour, nil, func(e *int, err error) {
		mu.Lock()
		defer mu.Unlock()
		recorded = append(recorded, record{e: e, err: err})
	})
	var first = mustGet(t, p)
	var extra = mustGet(t, p)
	p.Put(extra)
	ageAll(p)
	p.clear()
	mu.Lock()
	if len(recorded) != 1 || recorded[0].e != extra || recorded[0].err != errTestClose {
		mu.Unlock()
		t.Fatalf("onCloseError records = %v, want destroyed extra with errTestClose", recorded)
	}
	mu.Unlock()
	p.Put(first)
	p.Close()
	mu.Lock()
	defer mu.Unlock()
	if len(recorded) != 2 {
		t.Fatalf("records = %d, want 2 after close of remaining element", len(recorded))
	}
}

func TestMaxBlocksAndWakes(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 2, time.Hour, nil, nil)
	var first = mustGet(t, p)
	var second = mustGet(t, p)
	if liveOf(p) != 2 {
		t.Fatalf("live = %d, want max 2", liveOf(p))
	}
	var done = make(chan *int, 1)
	go func() {
		var e, err = p.Get()
		if err != nil {
			done <- nil
			return
		}
		done <- e
	}()
	select {
	case <-done:
		t.Fatal("get returned despite live == max and empty pool")
	case <-time.After(100 * time.Millisecond):
	}
	p.Put(first)
	var got *int
	select {
	case got = <-done:
	case <-time.After(time.Second):
		t.Fatal("get did not wake on put")
	}
	if got != first {
		t.Fatal("waiter got wrong element")
	}
	p.Put(second)
	p.Put(got)
	p.Close()
	f.leakCheck(t)
}

func TestGetCreateFailRollback(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 5, time.Hour, nil, nil)
	var first = mustGet(t, p)
	f.failCreate.Store(true)
	var e *int
	var err error
	if e, err = p.Get(); !errors.Is(err, errTestCreate) {
		t.Fatalf("err = %v, want wrapped errTestCreate", err)
	}
	if e != nil {
		t.Fatal("element returned on create failure")
	}
	if liveOf(p) != 1 {
		t.Fatalf("live = %d, want 1 (reservation rolled back)", liveOf(p))
	}
	if poolLen(p) != 0 {
		t.Fatal("pool changed on create failure")
	}
	p.Put(first)
	p.Close()
	f.leakCheck(t)
}

func TestCloseWithFailedCreate(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 2, time.Hour, nil, nil)
	var e1 = mustGet(t, p)
	f.failCreate.Store(true)
	var done = make(chan struct{})
	go func() {
		p.Close()
		close(done)
	}()
	var err error
	if _, err = p.Get(); err != nil && !errors.Is(err, errTestCreate) && !errors.Is(err, ErrPoolClosed) {
		t.Fatalf("unexpected get error: %v", err)
	}
	p.Put(e1)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("close hung after failed reservation")
	}
	f.leakCheck(t)
}

func TestClearTicker(t *testing.T) {
	var f = &factory{}
	var p = testPool(t, f, 1, 4, 30*time.Millisecond, nil, nil)
	var first = mustGet(t, p)
	var second = mustGet(t, p)
	p.Put(first)
	p.Put(second)
	var deadline = time.Now().Add(1 * time.Second)
	for {
		var lv = liveOf(p)
		if lv == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("ticker did not clear excess: live = %d, want 1", lv)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(f.closedIDs()) != 1 {
		t.Fatalf("closed %d elements, want 1", len(f.closedIDs()))
	}
	p.Close()
	f.leakCheck(t)
}

var errTestCreate = errors.New("test create failure")
var errTestClose = errors.New("test close failure")

type factory struct {
	mu         sync.Mutex
	seq        int
	created    []*int
	closed     []*int
	closeErr   error
	failCreate atomic.Bool
}

func (f *factory) newElem() (*int, error) {
	if f.failCreate.Load() {
		return nil, errTestCreate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	var id = f.seq
	f.created = append(f.created, &id)
	return &id, nil
}

func (f *factory) closeElem(e *int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, e)
	return f.closeErr
}

func (f *factory) closedIDs() map[int]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids = make(map[int]int)
	for _, e := range f.closed {
		ids[*e]++
	}
	return ids
}

func (f *factory) leakCheck(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.created) != len(f.closed) {
		t.Errorf("leaked elements: created %d, closed %d", len(f.created), len(f.closed))
	}
}

func testPool(t *testing.T, f *factory, min, max uint64, scan time.Duration, weight func(*int) uint64, onErr func(*int, error)) *Pool[int] {
	t.Helper()
	var p *Pool[int]
	var err error
	if p, err = New(PoolOptions[int]{
		MinSize:      min,
		MaxSize:      max,
		New:          f.newElem,
		Close:        f.closeElem,
		Weight:       weight,
		OnCloseError: onErr,
		ScanDuration: scan,
	}); err != nil {
		t.Fatalf("new pool: %v", err)
	}
	return p
}

func mustGet(t *testing.T, p *Pool[int]) *int {
	t.Helper()
	var e *int
	var err error
	if e, err = p.Get(); err != nil {
		t.Fatalf("get: %v", err)
	}
	return e
}

func liveOf(p *Pool[int]) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.live
}

func poolLen(p *Pool[int]) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.pool)
}

func ageAll(p *Pool[int]) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var old = time.Now().Add(-2 * time.Hour)
	for i := range p.pool {
		p.pool[i].idleAt = old
	}
}
