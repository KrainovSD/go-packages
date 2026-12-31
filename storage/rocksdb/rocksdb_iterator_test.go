//go:build cgo

package rocksdb

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"
)

func TestIteratorSeekToFirstAndNext(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var keys, values [][]byte
	for key, value := iter.SeekToFirst(); iter.Valid(); key, value = iter.Next() {
		keys = append(keys, append([]byte(nil), key...))
		values = append(values, append([]byte(nil), value...))
	}
	if err = iter.Err(); err != nil {
		t.Fatalf("iter err: %v", err)
	}
	assertKV(t, keys, values,
		[][]byte{[]byte("k1"), []byte("k2"), []byte("k3"), []byte("k4"), []byte("k5")},
		[][]byte{[]byte("v1"), []byte("v2"), []byte("v3"), []byte("v4"), []byte("v5")})
}

func TestIteratorSeekToLastAndPrev(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var keys, values [][]byte
	for key, value := iter.SeekToLast(); iter.Valid(); key, value = iter.Prev() {
		keys = append(keys, append([]byte(nil), key...))
		values = append(values, append([]byte(nil), value...))
	}
	if err = iter.Err(); err != nil {
		t.Fatalf("iter err: %v", err)
	}
	assertKV(t, keys, values,
		[][]byte{[]byte("k5"), []byte("k4"), []byte("k3"), []byte("k2"), []byte("k1")},
		[][]byte{[]byte("v5"), []byte("v4"), []byte("v3"), []byte("v2"), []byte("v1")})
}

func TestIteratorSeek(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var key, value = iter.Seek([]byte("k3"))
	if !bytes.Equal(key, []byte("k3")) || !bytes.Equal(value, []byte("v3")) {
		t.Fatalf("seek k3 = %q/%q, want k3/v3", key, value)
	}
	var current, currentValue = iter.Current()
	if !bytes.Equal(current, []byte("k3")) || !bytes.Equal(currentValue, []byte("v3")) {
		t.Fatalf("current after seek = %q/%q, want k3/v3", current, currentValue)
	}
	key, value = iter.Seek([]byte("k"))
	if !bytes.Equal(key, []byte("k1")) || !bytes.Equal(value, []byte("v1")) {
		t.Fatalf("seek k = %q/%q, want k1/v1", key, value)
	}

	key, value = iter.Seek([]byte("zz"))
	if key != nil || value != nil {
		t.Fatalf("seek zz = %q/%q, want nil/nil", key, value)
	}
	if iter.Valid() {
		t.Fatal("valid after seek beyond last, want invalid")
	}
	if err = iter.Err(); err != nil {
		t.Fatalf("iter err after exhausted seek: %v", err)
	}
}

func TestIteratorSeekForPrev(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var key, value = iter.SeekForPrev([]byte("k4"))
	if !bytes.Equal(key, []byte("k4")) || !bytes.Equal(value, []byte("v4")) {
		t.Fatalf("seek for prev k4 = %q/%q, want k4/v4", key, value)
	}
	var next, nextValue = iter.Prev()
	if !bytes.Equal(next, []byte("k3")) || !bytes.Equal(nextValue, []byte("v3")) {
		t.Fatalf("prev after seek for prev = %q/%q, want k3/v3", next, nextValue)
	}
	key, value = iter.SeekForPrev([]byte("a"))
	if key != nil || value != nil {
		t.Fatalf("seek for prev below first = %q/%q, want nil/nil", key, value)
	}
	if iter.Valid() {
		t.Fatal("valid after seek for prev below first, want invalid")
	}
}

func TestIteratorEmptyCF(t *testing.T) {
	var db = testDatabase(t)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	if key, value := iter.SeekToFirst(); key != nil || value != nil {
		t.Fatalf("seek to first on empty cf = %q/%q, want nil/nil", key, value)
	}
	if iter.Valid() {
		t.Fatal("valid on empty cf, want invalid")
	}
	if err = iter.Err(); err != nil {
		t.Fatalf("iter err on empty cf: %v", err)
	}
}

func TestIteratorViewsAreValidOnlyUntilNextCall(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var first, _ = iter.SeekToFirst()
	var copied = append([]byte(nil), first...)
	var next, _ = iter.Next()
	if !bytes.Equal(copied, []byte("k1")) {
		t.Fatalf("copied first key = %q, want k1", copied)
	}
	if !bytes.Equal(next, []byte("k2")) {
		t.Fatalf("next = %q, want k2", next)
	}
	if !bytes.Equal(first, []byte("k2")) {
		t.Fatalf("old view after next = %q, want overwritten to k2 (zero-copy contract)", first)
	}
}

func TestIteratorSnapshot(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write k1: %v", err)
	}
	var snap *Snapshot
	if snap, err = db.Snapshot(); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k2"), Value: []byte("v2")}); err != nil {
		t.Fatalf("write k2: %v", err)
	}
	var snapIter *Iterator
	if snapIter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0, Snapshot: snap}); err != nil {
		t.Fatalf("iter with snapshot: %v", err)
	}
	defer snap.Release()
	var key, value = snapIter.SeekToFirst()
	if !bytes.Equal(key, []byte("k1")) || !bytes.Equal(value, []byte("v1")) {
		t.Fatalf("snapshot iter first = %q/%q, want k1/v1", key, value)
	}
	key, value = snapIter.Next()
	if key != nil || value != nil {
		t.Fatalf("snapshot iter second = %q/%q, want nil/nil", key, value)
	}
	var liveIter *Iterator
	if liveIter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0}); err != nil {
		t.Fatalf("iter without snapshot: %v", err)
	}
	defer liveIter.Close()
	var liveKeys, liveValues [][]byte
	for k, v := liveIter.SeekToFirst(); liveIter.Valid(); k, v = liveIter.Next() {
		liveKeys = append(liveKeys, append([]byte(nil), k...))
		liveValues = append(liveValues, append([]byte(nil), v...))
	}
	assertKV(t, liveKeys, liveValues, [][]byte{[]byte("k1"), []byte("k2")}, [][]byte{[]byte("v1"), []byte("v2")})
	if err = snapIter.Close(); err != nil {
		t.Fatalf("close snapshot iter: %v", err)
	}
	if err = snap.Release(); err != nil {
		t.Fatalf("double release snapshot after iter close: %v", err)
	}
}

func TestIteratorWithPrefixReader(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("p:1"), Value: []byte("v1"), CF: 5, Operation: OPERATION_PUT},
		{Key: []byte("p:2"), Value: []byte("v2"), CF: 5, Operation: OPERATION_PUT},
		{Key: []byte("other"), Value: []byte("keep"), CF: 5, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	var iter *Iterator
	if iter, err = db.NewIter(&IteratorOptions{CF: 5, Reader: 1}); err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var key, value = iter.Seek([]byte("p:"))
	if !bytes.Equal(key, []byte("p:1")) || !bytes.Equal(value, []byte("v1")) {
		t.Fatalf("prefix iter seek p: = %q/%q, want p:1/v1", key, value)
	}
	key, value = iter.Next()
	if !bytes.Equal(key, []byte("p:2")) || !bytes.Equal(value, []byte("v2")) {
		t.Fatalf("prefix iter next = %q/%q, want p:2/v2", key, value)
	}
}

func TestIteratorClose(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0})
	if err != nil {
		t.Fatalf("iter: %v", err)
	}
	if _, _ = iter.SeekToFirst(); !iter.Valid() {
		t.Fatal("valid after seek to first, want valid")
	}
	if err = iter.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err = iter.Close(); err != nil {
		t.Fatalf("double close: %v", err)
	}
	if iter.Valid() {
		t.Fatal("valid after close, want invalid")
	}
	if key, value := iter.Next(); key != nil || value != nil {
		t.Fatalf("next after close = %q/%q, want nil/nil", key, value)
	}
	if key, value := iter.Current(); key != nil || value != nil {
		t.Fatalf("current after close = %q/%q, want nil/nil", key, value)
	}
	if key, value := iter.Seek([]byte("k1")); key != nil || value != nil {
		t.Fatalf("seek after close = %q/%q, want nil/nil", key, value)
	}
	if err = iter.Err(); err != ErrIteratorClosed {
		t.Fatalf("err after close = %v, want ErrIteratorClosed", err)
	}
}

func TestIteratorInvalidOptions(t *testing.T) {
	var db = testDatabase(t)
	var iter, err = db.NewIter(&IteratorOptions{CF: 99, Reader: 0})
	if err == nil {
		iter.Close()
		t.Fatalf("iter invalid cf: expected error, got iterator")
	}
	if iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 99}); err == nil {
		iter.Close()
		t.Fatalf("iter invalid reader: expected error, got iterator")
	}
}

func TestIteratorConcurrentWithWrites(t *testing.T) {
	var db = testDatabase(t)
	var err error
	var seed = make([]WriteBatchOptions, 0, 50)
	for i := range 50 {
		seed = append(seed, WriteBatchOptions{
			Key:       fmt.Appendf(nil, "k%02d", i),
			Value:     fmt.Appendf(nil, "v%d", i),
			CF:        3,
			Operation: OPERATION_PUT,
		})
	}
	if err = db.WriteBatch(0, seed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	var iter *Iterator
	if iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 0}); err != nil {
		t.Fatalf("iter: %v", err)
	}
	defer iter.Close()
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 50 {
			if err := db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: fmt.Appendf(nil, "n%02d", i), Value: []byte("n")}); err != nil {
				t.Errorf("concurrent write: %v", err)
				return
			}
		}
	})
	var count int
	for _, _ = iter.SeekToFirst(); iter.Valid(); _, _ = iter.Next() {
		count++
	}
	wg.Wait()
	if err = iter.Err(); err != nil {
		t.Fatalf("iter err: %v", err)
	}
	if count != 50 {
		t.Fatalf("iterated %d keys, want 50", count)
	}
}

func TestIteratorTailingReaderSeesNewWritesOnReseek(t *testing.T) {
	var opts = testDatabaseOptions(t)
	opts.Rocks.Readers = append(opts.Rocks.Readers, ReaderOptions{
		FillCache: new(true),
		Tailing:   new(true),
	})
	var db, err = NewRocksDB(context.Background(), opts)
	if err != nil {
		t.Fatalf("new rocksdb with tailing reader: %v", err)
	}
	t.Cleanup(db.Close)
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write k1: %v", err)
	}
	var iter *Iterator
	if iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 2}); err != nil {
		t.Fatalf("tailing iter: %v", err)
	}
	defer iter.Close()
	var key, value = iter.SeekToFirst()
	if !bytes.Equal(key, []byte("k1")) || !bytes.Equal(value, []byte("v1")) {
		t.Fatalf("tailing iter first = %q/%q, want k1/v1", key, value)
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k2"), Value: []byte("v2")}); err != nil {
		t.Fatalf("write k2: %v", err)
	}
	var keys, values [][]byte
	for k, v := iter.SeekToFirst(); iter.Valid(); k, v = iter.Next() {
		keys = append(keys, append([]byte(nil), k...))
		values = append(values, append([]byte(nil), v...))
	}
	if err = iter.Err(); err != nil {
		t.Fatalf("iter err: %v", err)
	}
	assertKV(t, keys, values, [][]byte{[]byte("k1"), []byte("k2")}, [][]byte{[]byte("v1"), []byte("v2")})
}
