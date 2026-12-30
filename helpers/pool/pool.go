package pool

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/KrainovSD/go-packages/helpers"
)

type entry[T any] struct {
	value  *T
	idleAt time.Time
	weight uint64
}

type Pool[T any] struct {
	pool         []entry[T]
	live         uint64
	minSize      uint64
	maxSize      uint64
	scanDuration time.Duration
	new          func() (*T, error)
	close        func(*T) error
	weight       func(*T) uint64
	onCloseError func(*T, error)
	mu           sync.Mutex
	getCond      *sync.Cond
	closedChan   chan struct{}
	pendingChan  chan struct{}
	closed       bool
}

type PoolOptions[T any] struct {
	MinSize      uint64
	MaxSize      uint64
	New          func() (*T, error)
	Close        func(*T) error
	Weight       func(*T) uint64
	OnCloseError func(*T, error)
	ScanDuration time.Duration
}

var ErrPoolClosed = errors.New("pool is closed")

func New[T any](opts PoolOptions[T]) (*Pool[T], error) {
	if opts.New == nil {
		return nil, errors.New("pool: New is required")
	}
	if opts.Close == nil {
		return nil, errors.New("pool: Close is required")
	}
	if opts.ScanDuration < 0 {
		return nil, errors.New("pool: ScanDuration must not be negative")
	}
	if opts.MaxSize > 0 && opts.MaxSize < opts.MinSize {
		return nil, errors.New("pool: MaxSize must be greater than or equal to MinSize")
	}
	var minSize = helpers.WithDefault(opts.MinSize, uint64(runtime.NumCPU()))
	var scanDuration = helpers.WithDefault(opts.ScanDuration, 30*time.Second)
	var maxSize = helpers.WithDefault(opts.MaxSize, minSize*3)
	var now = time.Now()
	var pool = make([]entry[T], 0, minSize)
	for range minSize {
		var e, err = opts.New()
		if err != nil {
			for _, created := range pool {
				if err := opts.Close(created.value); err != nil && opts.OnCloseError != nil {
					opts.OnCloseError(created.value, err)
				}
			}
			return nil, fmt.Errorf("pool: create element: %w", err)
		}
		pool = append(pool, entry[T]{value: e, idleAt: now})
	}
	var p = Pool[T]{
		pool:         pool,
		live:         minSize,
		minSize:      minSize,
		maxSize:      maxSize,
		scanDuration: scanDuration,
		new:          opts.New,
		close:        opts.Close,
		weight:       opts.Weight,
		onCloseError: opts.OnCloseError,
		closedChan:   make(chan struct{}),
	}
	p.getCond = sync.NewCond(&p.mu)
	go func() {
		var t = time.NewTicker(scanDuration)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				p.clear()
			case <-p.closedChan:
				return
			}
		}
	}()
	return &p, nil
}

func (p *Pool[T]) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.closedChan)
	var pool = p.pool
	var live = p.live - uint64(len(pool))
	p.live = live
	p.pool = p.pool[:0]
	p.pendingChan = make(chan struct{})
	p.getCond.Broadcast()
	p.mu.Unlock()
	p.destroyElements(pool)
	if live > 0 {
		<-p.pendingChan
	}
}

func (p *Pool[T]) Get() (*T, error) {
	p.mu.Lock()
	for {
		if p.closed {
			p.mu.Unlock()
			return nil, ErrPoolClosed
		}
		var length = len(p.pool)
		if length > 0 {
			var e = p.pool[length-1].value
			p.pool = p.pool[:length-1]
			p.mu.Unlock()
			return e, nil
		}
		if p.live < p.maxSize {
			p.live++
			p.mu.Unlock()
			var e, err = p.new()
			if err != nil {
				p.mu.Lock()
				p.live--
				var last = p.live == 0
				p.getCond.Signal()
				p.mu.Unlock()
				if last {
					close(p.pendingChan)
				}
				return nil, fmt.Errorf("pool: create element: %w", err)
			}
			return e, nil
		}
		p.getCond.Wait()
	}
}

func (p *Pool[T]) Put(e *T) {
	p.mu.Lock()
	if p.closed {
		p.live--
		var last = p.live == 0
		p.mu.Unlock()
		p.destroyElements([]entry[T]{{value: e}})
		if last {
			close(p.pendingChan)
		}
		return
	}
	p.pool = append(p.pool, entry[T]{value: e, idleAt: time.Now()})
	p.mu.Unlock()
	p.getCond.Signal()
}

func (p *Pool[T]) clear() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	var excess = int(p.live - p.minSize)
	if excess <= 0 {
		p.mu.Unlock()
		return
	}
	var now = time.Now()
	var stale = 0
	for i := range p.pool {
		if now.Sub(p.pool[i].idleAt) > p.scanDuration {
			stale++
		}
	}
	if stale == 0 {
		p.mu.Unlock()
		return
	}
	if len(p.pool) < excess {
		excess = len(p.pool)
	}
	if stale < excess {
		excess = stale
	}
	var victims []entry[T]
	if p.weight == nil {
		victims = make([]entry[T], excess)
		copy(victims, p.pool[:excess])
		p.pool = p.pool[excess:]
	} else {
		for i := range p.pool {
			p.pool[i].weight = p.weight(p.pool[i].value)
		}
		slices.SortFunc(p.pool, func(a entry[T], b entry[T]) int {
			return cmp.Compare(a.weight, b.weight)
		})
		victims = make([]entry[T], excess)
		copy(victims, p.pool[:excess])
		p.pool = p.pool[excess:]
	}
	p.live -= uint64(len(victims))
	p.mu.Unlock()
	p.destroyElements(victims)
}

func (p *Pool[T]) destroyElements(elements []entry[T]) {
	for _, e := range elements {
		if err := p.close(e.value); err != nil && p.onCloseError != nil {
			p.onCloseError(e.value, err)
		}
	}
}
