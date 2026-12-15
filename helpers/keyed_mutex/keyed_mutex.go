package keyedmutex

import (
	"fmt"
	"sync"
)

type mutex struct {
	mu   sync.Mutex
	used int
}

type Mutex[T comparable] struct {
	mu  sync.Mutex
	mus map[T]*mutex
}

func New[T comparable]() *Mutex[T] {
	return &Mutex[T]{
		mus: make(map[T]*mutex),
	}
}

func (m *Mutex[T]) TryLock(key T) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	var raw, ok = m.mus[key]
	if !ok {
		raw = &mutex{}
		m.mus[key] = raw
	}
	if !raw.mu.TryLock() {
		return false
	}
	raw.used++
	return true
}

func (m *Mutex[T]) Lock(key T) {
	m.mu.Lock()
	var raw, ok = m.mus[key]
	if !ok {
		raw = &mutex{}
		m.mus[key] = raw
	}
	raw.used++
	m.mu.Unlock()
	raw.mu.Lock()
}

func (m *Mutex[T]) Unlock(key T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var raw, ok = m.mus[key]
	if !ok {
		panic(fmt.Sprintf("mutex for key %v not found", key))
	}
	raw.mu.Unlock()
	raw.used--
	if raw.used == 0 {
		delete(m.mus, key)
	}
}
