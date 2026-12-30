//go:build cgo

package rocksdb

/*
#include "db.h"
*/
import "C"
import (
	"fmt"
	"sync/atomic"
)

type Snapshot struct {
	db  *DB
	c   *C.rocksdb_snapshot_t
	seq uint64

	released atomic.Bool
}

func (db *DB) Snapshot() (*Snapshot, error) {
	if err := db.lockWorker(); err != nil {
		return nil, err
	}
	var seq C.uint64_t
	var cErr CError
	var cSnap = C.db_snapshot_create(db.db, &seq, &cErr.p)
	db.unlockWorker()
	if err := cErr.Error(); err != nil || cSnap == nil {
		if err == nil {
			err = fmt.Errorf("snapshot create failed")
		}
		return nil, fmt.Errorf("create snapshot: %w", err)
	}
	return &Snapshot{
		db:  db,
		c:   cSnap,
		seq: uint64(seq),
	}, nil
}

func (s *Snapshot) Sequence() uint64 {
	return s.seq
}

func (s *Snapshot) Release() error {
	if !s.released.CompareAndSwap(false, true) {
		return nil
	}
	if err := s.db.lockWorker(); err != nil {
		return err
	}
	var cErr CError
	C.db_snapshot_release(s.db.db, s.c, &cErr.p)
	s.db.unlockWorker()
	if err := cErr.Error(); err != nil {
		return fmt.Errorf("release snapshot: %w", err)
	}
	return nil
}

func readSnapshot(opts *Snapshot) *C.rocksdb_snapshot_t {
	if opts == nil {
		return nil
	}
	return opts.c
}
