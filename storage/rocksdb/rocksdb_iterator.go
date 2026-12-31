//go:build cgo

package rocksdb

/*
#cgo CFLAGS: -I./connector
#include "iter.h"
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

type Iterator struct {
	db     *DB
	c      *C.db_iterator_t
	closed atomic.Bool
}

func (db *DB) NewIter(opts *IteratorOptions) (*Iterator, error) {
	if err := db.lockWorker(); err != nil {
		return nil, err
	}
	var cErr CError
	var cIter = C.db_iterator_create(db.db, C.uint8_t(opts.CF), C.uint8_t(opts.Reader), readSnapshot(opts.Snapshot), &cErr.p)
	db.unlockWorker()
	var err error
	if err = cErr.Error(); err != nil || cIter == nil {
		if err == nil {
			err = fmt.Errorf("rocksdb: create iterator failed")
		}
		return nil, fmt.Errorf("create iterator cf %d: %w", opts.CF, err)
	}
	return &Iterator{
		db: db,
		c:  cIter,
	}, nil
}

func (it *Iterator) Valid() bool {
	if !it.acquire() {
		return false
	}
	var valid = C.db_iterator_valid(it.c) != 0
	it.db.unlockWorker()
	return valid
}

func (it *Iterator) Current() ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_current(it.c, &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) Next() ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_next(it.c, &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) Prev() ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_prev(it.c, &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) SeekToFirst() ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_seek_to_first(it.c, &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) SeekToLast() ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_seek_to_last(it.c, &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) Seek(target []byte) ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var cTarget *C.char
	if len(target) > 0 {
		cTarget = (*C.char)(unsafe.Pointer(&target[0]))
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_seek(it.c, cTarget, C.size_t(len(target)), &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) SeekForPrev(target []byte) ([]byte, []byte) {
	if !it.acquire() {
		return nil, nil
	}
	var cTarget *C.char
	if len(target) > 0 {
		cTarget = (*C.char)(unsafe.Pointer(&target[0]))
	}
	var key, value *C.char
	var keyLen, valueLen C.size_t
	var valid C.uchar
	C.db_iterator_seek_for_prev(it.c, cTarget, C.size_t(len(target)), &key, &keyLen, &value, &valueLen, &valid)
	it.db.unlockWorker()
	if valid == 0 {
		return nil, nil
	}
	return viewBytes(unsafe.Pointer(key), uint64(keyLen)), viewBytes(unsafe.Pointer(value), uint64(valueLen))
}

func (it *Iterator) Err() error {
	if it == nil || it.c == nil || it.closed.Load() {
		return ErrIteratorClosed
	}
	if err := it.db.lockWorker(); err != nil {
		return err
	}
	var cErr CError
	C.db_iterator_get_error(it.c, &cErr.p)
	it.db.unlockWorker()
	var err error
	if err = cErr.Error(); err != nil {
		return fmt.Errorf("iterator error: %w", err)
	}
	return nil
}

func (it *Iterator) Close() error {
	if it == nil || !it.closed.CompareAndSwap(false, true) {
		return nil
	}
	if err := it.db.lockWorker(); err != nil {
		return err
	}
	C.db_iterator_destroy(it.c)
	it.db.unlockWorker()
	it.c = nil
	return nil
}

func (it *Iterator) acquire() bool {
	if it == nil || it.c == nil || it.closed.Load() {
		return false
	}
	return it.db.lockWorker() == nil
}
