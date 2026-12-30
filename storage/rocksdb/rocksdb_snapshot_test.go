//go:build cgo

package rocksdb

import (
	"bytes"
	"errors"
	"testing"
)

func TestSnapshotIsolation(t *testing.T) {
	var db = testDatabase(t)
	defer db.Close()
	var err error
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write k1: %v", err)
	}
	var snap *Snapshot
	if snap, err = db.Snapshot(); err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	if snap.Sequence() == 0 {
		t.Fatalf("snapshot sequence = 0")
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v2")}); err != nil {
		t.Fatalf("write k1 v2: %v", err)
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k2"), Value: []byte("v2")}); err != nil {
		t.Fatalf("write k2: %v", err)
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: snap}); err != nil {
		t.Fatalf("read k1 under snapshot: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v1")) {
		t.Fatalf("k1 under snapshot = %q, want v1", got)
	}
	single.Close()
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k2"), Snapshot: snap}); err != nil {
		t.Fatalf("read k2 under snapshot: %v", err)
	}
	if got := single.Read(); got != nil {
		t.Fatalf("k2 under snapshot = %q, want nil", got)
	}
	single.Close()
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read k1 without snapshot: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v2")) {
		t.Fatalf("k1 without snapshot = %q, want v2", got)
	}
	single.Close()
	var all *MultipleData
	if all, err = db.ReadAll(&ReadAllOptions{CF: 3, Reader: 0, ReturnKeys: true, Snapshot: snap}); err != nil {
		t.Fatalf("read all under snapshot: %v", err)
	}
	var keys [][]byte
	for key, value := range all.Iter() {
		keys = append(keys, key)
		if bytes.Equal(key, []byte("k1")) && !bytes.Equal(value, []byte("v1")) {
			t.Fatalf("k1 in read all under snapshot = %q, want v1", value)
		}
	}
	all.Close()
	if len(keys) != 1 {
		t.Fatalf("read all under snapshot keys = %v, want [k1]", keys)
	}
	if err = snap.Release(); err != nil {
		t.Fatalf("release snapshot: %v", err)
	}
}

func TestSnapshotBatches(t *testing.T) {
	var db = testDatabase(t)
	defer db.Close()
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("k1"), Value: []byte("v1"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("k2"), Value: []byte("v2"), CF: 4, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch: %v", err)
	}
	var snap *Snapshot
	if snap, err = db.Snapshot(); err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v2")}); err != nil {
		t.Fatalf("write k1 v2: %v", err)
	}
	var data *MultipleData
	if data, err = db.ReadBatchSingle(&ReadBatchSingleOptions{
		Keys: [][]byte{[]byte("k1")}, Cf: 3, Reader: 0, Snapshot: snap,
	}); err != nil {
		t.Fatalf("read batch single under snapshot: %v", err)
	}
	for key, value := range data.Iter() {
		if bytes.Equal(key, []byte("k1")) && !bytes.Equal(value, []byte("v1")) {
			t.Fatalf("k1 in batch under snapshot = %q, want v1", value)
		}
	}
	data.Close()
	var multi *MultipleCFData
	if multi, err = db.ReadBatchMultiple(&ReadBatchMultipleOptions{
		Keys: [][]byte{[]byte("k1"), []byte("k2")}, CFs: []uint8{3, 4}, Reader: 0, Snapshot: snap,
	}); err != nil {
		t.Fatalf("read batch multi under snapshot: %v", err)
	}
	for _, cfData := range multi.Iter() {
		if cfData.CF == 3 && !bytes.Equal(cfData.Data, []byte("v1")) {
			t.Fatalf("cf3 k1 in multi batch under snapshot = %q, want v1", cfData.Data)
		}
	}
	multi.Close()
	if err = snap.Release(); err != nil {
		t.Fatalf("release snapshot: %v", err)
	}
}

func TestSnapshotReleaseValidation(t *testing.T) {
	var db = testDatabase(t)
	defer db.Close()
	var err error
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write k1: %v", err)
	}
	var snap *Snapshot
	if snap, err = db.Snapshot(); err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	if err = snap.Release(); err != nil {
		t.Fatalf("release snapshot: %v", err)
	}
	if err = snap.Release(); err != nil {
		t.Fatalf("second release snapshot: %v", err)
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: snap}); err == nil {
		single.Close()
		t.Fatalf("read under released snapshot: want error")
	}
}

func TestSnapshotAfterClose(t *testing.T) {
	var db = testDatabase(t)
	db.Close()
	if _, err := db.Snapshot(); !errors.Is(err, ErrDBClosed) {
		t.Fatalf("snapshot after close err = %v, want ErrDBClosed", err)
	}
}
