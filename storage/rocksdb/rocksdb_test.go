//go:build cgo

package rocksdb

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestOpenClose(t *testing.T) {
	var db, err = NewRocksDB(context.Background(), testDatabaseOptions(t))
	if err != nil {
		t.Fatalf("new rocksdb: %v", err)
	}
	db.Close()
	var reopened *DB
	if reopened, err = NewRocksDB(context.Background(), testDatabaseOptions(t)); err != nil {
		t.Fatalf("reopen rocksdb: %v", err)
	}
	reopened.Close()
}

func TestWritePutReadDelete(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write put: %v", err)
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v1")) {
		t.Fatalf("value = %q, want v1", got)
	}
	single.Close()

	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("missing"), Snapshot: nil}); err != nil {
		t.Fatalf("read missing: %v", err)
	}
	if got := single.Read(); got != nil {
		t.Fatalf("missing value = %q, want nil", got)
	}
	single.Close()

	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_DELETE, Key: []byte("k1"), Value: nil}); err != nil {
		t.Fatalf("write delete: %v", err)
	}
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read after delete: %v", err)
	}
	if got := single.Read(); got != nil {
		t.Fatalf("deleted value = %q, want nil", got)
	}
	single.Close()
}

func TestWriteBatchReadAllDelete(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("k1"), Value: []byte("v1"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("k2"), Value: []byte("v2"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("k3"), Value: []byte("v3"), CF: 3, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch put: %v", err)
	}
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true})
	assertKV(t, keys, values,
		[][]byte{[]byte("k1"), []byte("k2"), []byte("k3")},
		[][]byte{[]byte("v1"), []byte("v2"), []byte("v3")})

	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("k1"), CF: 3, Operation: OPERATION_DELETE},
		{Key: []byte("k4"), Value: []byte("v4"), CF: 3, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch delete + put: %v", err)
	}
	keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true})
	assertKV(t, keys, values,
		[][]byte{[]byte("k2"), []byte("k3"), []byte("k4")},
		[][]byte{[]byte("v2"), []byte("v3"), []byte("v4")})
}

func TestReadAllOffset(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Offset: 2})
	assertKV(t, keys, values,
		[][]byte{[]byte("k3"), []byte("k4"), []byte("k5")},
		[][]byte{[]byte("v3"), []byte("v4"), []byte("v5")})
}

func TestReadAllLimit(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Limit: 2})
	assertKV(t, keys, values,
		[][]byte{[]byte("k1"), []byte("k2")},
		[][]byte{[]byte("v1"), []byte("v2")})
}

func TestReadAllCursor(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Cursor: []byte("k2")})
	assertKV(t, keys, values,
		[][]byte{[]byte("k3"), []byte("k4"), []byte("k5")},
		[][]byte{[]byte("v3"), []byte("v4"), []byte("v5")})

	keys, values = readAllKV(t, db, &ReadAllOptions{
		CF:         3,
		ReturnKeys: true,
		Cursor:     []byte("k1"),
		Offset:     1,
		Limit:      2,
	})
	assertKV(t, keys, values,
		[][]byte{[]byte("k3"), []byte("k4")},
		[][]byte{[]byte("v3"), []byte("v4")})
}

func TestReadAllReverse(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Reverse: true})
	assertKV(t, keys, values,
		[][]byte{[]byte("k5"), []byte("k4"), []byte("k3"), []byte("k2"), []byte("k1")},
		[][]byte{[]byte("v5"), []byte("v4"), []byte("v3"), []byte("v2"), []byte("v1")})
}

func TestWriteBatchPrefixSpread(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("p:1"), Value: []byte("A"), CF: 5, Operation: OPERATION_PUT},
		{Key: []byte("p:2"), Value: []byte("B"), CF: 5, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch: %v", err)
	}
	var prefixReader uint8 = 1
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("p:"), Value: []byte("X"), CF: 5, Reader: &prefixReader, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch spread: %v", err)
	}
	var all *MultipleData
	if all, err = db.ReadAll(&ReadAllOptions{CF: 5, ReturnKeys: true, Limit: 100}); err != nil {
		t.Fatalf("read all: %v", err)
	}
	for key, value := range all.Iter() {
		if !bytes.Equal(value, []byte("X")) {
			t.Fatalf("key %q value = %q, want X", key, value)
		}
	}
	all.Close()
	var batch *MultipleData
	if batch, err = db.ReadBatchSingle(&ReadBatchSingleOptions{
		Keys: [][]byte{[]byte("p:1"), []byte("p:2")},
		Cf:   5,
	}); err != nil {
		t.Fatalf("read batch single: %v", err)
	}
	for key, value := range batch.Iter() {
		if !bytes.Equal(value, []byte("X")) {
			t.Fatalf("key %q value = %q, want X", key, value)
		}
	}
	batch.Close()
}

func TestWriteBatchDeletePrefix(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("p:1"), Value: []byte("v1"), CF: 5, Operation: OPERATION_PUT},
		{Key: []byte("p:2"), Value: []byte("v2"), CF: 5, Operation: OPERATION_PUT},
		{Key: []byte("other"), Value: []byte("keep"), CF: 5, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch put: %v", err)
	}
	var prefixReader uint8 = 1
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("p:"), CF: 5, Reader: &prefixReader, Operation: OPERATION_DELETE},
	}); err != nil {
		t.Fatalf("write batch delete prefix: %v", err)
	}
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 5, ReturnKeys: true})
	assertKV(t, keys, values, [][]byte{[]byte("other")}, [][]byte{[]byte("keep")})
}

func TestReadBatchSingle(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("a"), Value: []byte("va"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("b"), Value: []byte("vb"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("c"), Value: []byte("vc"), CF: 3, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch put: %v", err)
	}
	var sorted *MultipleData
	if sorted, err = db.ReadBatchSingle(&ReadBatchSingleOptions{
		Keys:       [][]byte{[]byte("a"), []byte("c")},
		Cf:         3,
		SortedKeys: true,
	}); err != nil {
		t.Fatalf("read batch single sorted: %v", err)
	}
	var keys, values [][]byte
	for key, value := range sorted.Iter() {
		keys = append(keys, key)
		values = append(values, value)
	}
	sorted.Close()
	assertKV(t, keys, values, [][]byte{[]byte("a"), []byte("c")}, [][]byte{[]byte("va"), []byte("vc")})

	var unsorted *MultipleData
	if unsorted, err = db.ReadBatchSingle(&ReadBatchSingleOptions{
		Keys: [][]byte{[]byte("c"), []byte("a")},
		Cf:   3,
	}); err != nil {
		t.Fatalf("read batch single unsorted: %v", err)
	}
	keys, values = nil, nil
	for key, value := range unsorted.Iter() {
		keys = append(keys, key)
		values = append(values, value)
	}
	unsorted.Close()
	assertKV(t, keys, values, [][]byte{[]byte("c"), []byte("a")}, [][]byte{[]byte("vc"), []byte("va")})

	var withMissing *MultipleData
	if withMissing, err = db.ReadBatchSingle(&ReadBatchSingleOptions{
		Keys: [][]byte{[]byte("a"), []byte("zz")},
		Cf:   3,
	}); err != nil {
		t.Fatalf("read batch single with missing: %v", err)
	}
	values = nil
	for _, value := range withMissing.Iter() {
		values = append(values, value)
	}
	withMissing.Close()
	if len(values) != 2 {
		t.Fatalf("values = %d, want 2", len(values))
	}
	if !bytes.Equal(values[0], []byte("va")) {
		t.Fatalf("value a = %q, want va", values[0])
	}
	if values[1] != nil {
		t.Fatalf("missing value = %q, want nil", values[1])
	}
}

func TestReadBatchMultiple(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("k1"), Value: []byte("v1"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("k2"), Value: []byte("v2"), CF: 4, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("write batch put: %v", err)
	}
	var multi *MultipleCFData
	if multi, err = db.ReadBatchMultiple(&ReadBatchMultipleOptions{
		Keys: [][]byte{[]byte("k1"), []byte("k2"), []byte("k3")},
		CFs:  []uint8{3, 4, 4},
	}); err != nil {
		t.Fatalf("read batch multi: %v", err)
	}
	var got []CFData
	for _, data := range multi.Iter() {
		got = append(got, data)
	}
	multi.Close()
	if len(got) != 3 {
		t.Fatalf("batch multi values = %d, want 3", len(got))
	}
	if !bytes.Equal(got[0].Data, []byte("v1")) || got[0].CF != 3 {
		t.Fatalf("k1 = %q cf %d, want v1 cf 3", got[0].Data, got[0].CF)
	}
	if !bytes.Equal(got[1].Data, []byte("v2")) || got[1].CF != 4 {
		t.Fatalf("k2 = %q cf %d, want v2 cf 4", got[1].Data, got[1].CF)
	}
	if got[2].Data != nil {
		t.Fatalf("missing k3 = %q, want nil", got[2].Data)
	}
}

func TestReadDumpWriteDump(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("d1"), Value: []byte("default"), CF: 0, Operation: OPERATION_PUT},
		{Key: []byte("k1"), Value: []byte("v1"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("k2"), Value: []byte("v2"), CF: 3, Operation: OPERATION_PUT},
		{Key: []byte("k1"), Value: []byte("other"), CF: 4, Operation: OPERATION_PUT},
	}); err != nil {
		t.Fatalf("seed write batch: %v", err)
	}

	var wg sync.WaitGroup
	var noiseWriter = func(id int) {
		defer wg.Done()
		var err error
		for i := range 50 {
			if err = db.Write(&WriteOptions{CF: 5, Writer: 0, Operation: OPERATION_PUT, Key: fmt.Appendf(nil, "w%d-%d", id, i), Value: []byte("noise")}); err != nil {
				t.Errorf("noise write: %v", err)
				return
			}
		}
	}
	var seedWriter = func() {
		defer wg.Done()
		var err error
		for range 50 {
			if err = db.WriteBatch(0, []WriteBatchOptions{
				{Key: []byte("d1"), Value: []byte("default"), CF: 0, Operation: OPERATION_PUT},
				{Key: []byte("k1"), Value: []byte("v1"), CF: 3, Operation: OPERATION_PUT},
				{Key: []byte("k2"), Value: []byte("v2"), CF: 3, Operation: OPERATION_PUT},
				{Key: []byte("k1"), Value: []byte("other"), CF: 4, Operation: OPERATION_PUT},
			}); err != nil {
				t.Errorf("seed rewrite: %v", err)
				return
			}
		}
	}
	var reader = func() {
		defer wg.Done()
		var err error
		for range 50 {
			var single *SingleData
			if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
				t.Errorf("read k1: %v", err)
				return
			}
			if got := single.Read(); !bytes.Equal(got, []byte("v1")) {
				t.Errorf("read k1 = %q, want v1", got)
				single.Close()
				return
			}
			single.Close()
			var all *MultipleData
			if all, err = db.ReadAll(&ReadAllOptions{CF: 4, ReturnKeys: true}); err != nil {
				t.Errorf("read all cf4: %v", err)
				return
			}
			all.Close()
		}
	}

	wg.Add(6)
	for id := range 2 {
		go noiseWriter(id)
	}
	for range 4 {
		go reader()
	}
	var dump []byte
	if dump, err = db.ReadDump(0); err != nil {
		t.Fatalf("read dump: %v", err)
	}
	wg.Wait()

	wg.Add(6)
	for range 2 {
		go seedWriter()
	}
	for range 4 {
		go reader()
	}
	if err = db.WriteDump(0, dump, true); err != nil {
		t.Fatalf("write dump force: %v", err)
	}
	wg.Wait()

	var restored []byte
	if restored, err = db.ReadDump(0); err != nil {
		t.Fatalf("read restored dump: %v", err)
	}
	if !bytes.Equal(dump, restored) {
		t.Fatalf("dump after force restore mismatch:\nfirst:  %s\nsecond: %s", dump, restored)
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 4, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read cf4 after restore: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("other")) {
		t.Fatalf("cf4 value after restore = %q, want other", got)
	}
	single.Close()

	var fresh = testDatabase(t)
	if err = fresh.WriteDump(0, dump, false); err != nil {
		t.Fatalf("write dump to fresh db: %v", err)
	}
	var freshDump []byte
	if freshDump, err = fresh.ReadDump(0); err != nil {
		t.Fatalf("read fresh dump: %v", err)
	}
	if !bytes.Equal(dump, freshDump) {
		t.Fatalf("fresh dump mismatch:\nfirst:  %s\nsecond: %s", dump, freshDump)
	}
	if single, err = fresh.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k2"), Snapshot: nil}); err != nil {
		t.Fatalf("read fresh k2: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v2")) {
		t.Fatalf("fresh k2 value = %q, want v2", got)
	}
	single.Close()
}

func TestDropAndRecreateCF(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err = db.Write(&WriteOptions{CF: 4, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("other")}); err != nil {
		t.Fatalf("write cf4: %v", err)
	}

	if err = db.DropAndRecreateCF(3); err != nil {
		t.Fatalf("drop and recreate cf: %v", err)
	}

	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read after drop: %v", err)
	}
	if got := single.Read(); got != nil {
		t.Fatalf("value after drop = %q, want nil", got)
	}
	single.Close()

	if single, err = db.Read(&ReadOptions{CF: 4, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read cf4: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("other")) {
		t.Fatalf("cf4 value = %q, want other", got)
	}
	single.Close()

	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k2"), Value: []byte("v2")}); err != nil {
		t.Fatalf("write after drop: %v", err)
	}
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k2"), Snapshot: nil}); err != nil {
		t.Fatalf("read k2: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v2")) {
		t.Fatalf("k2 value = %q, want v2", got)
	}
	single.Close()

	if err = db.DropAndRecreateCF(0); err == nil {
		t.Fatalf("drop default cf: expected error, got nil")
	}
}

func TestDropAndRecreateCFConcurrent(t *testing.T) {
	var db = testDatabase(t)
	var wg sync.WaitGroup
	var write = func(id int) {
		defer wg.Done()
		var err error
		for range 200 {
			if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: fmt.Appendf(nil, "k%d", id), Value: []byte("v")}); err != nil {
				t.Errorf("write: %v", err)
				return
			}
		}
	}
	wg.Add(4)
	for id := range 4 {
		go write(id)
	}
	var err error
	for range 10 {
		if err = db.DropAndRecreateCF(3); err != nil {
			t.Errorf("drop and recreate: %v", err)
			break
		}
	}
	wg.Wait()
}

func TestSetOptions(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.SetOptions(MutableDBOptions{
		MaxBackgroundJobs:               new(2),
		MaxTotalWalSize:                 new(uint64(32 << 20)),
		StatsDumpPeriodSec:              new(uint32(600)),
		DeleteObsoleteFilesPeriodMicros: new(uint64(30 * 60 * 1_000_000)),
		MaxOpenFiles:                    new(512),
	}); err != nil {
		t.Fatalf("set options: %v", err)
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write after set options: %v", err)
	}
	if err = db.SetOptions(MutableDBOptions{MaxOpenFiles: new(-1)}); err != nil {
		t.Fatalf("set options partial: %v", err)
	}
}

func TestSetCFOptions(t *testing.T) {
	var db = testDatabase(t)
	var err error
	if err = db.SetCFOptions(3, MutableCFOptions{
		Memtable: MutableMemtableOptions{
			WriteBufferSize:      new(uint64(8 << 20)),
			MaxWriteBufferNumber: new(6),
		},
		Compaction: MutableCompactionOptions{
			TargetFileSizeBase:             new(uint64(16 << 20)),
			TargetFileSizeMultiplier:       new(2),
			MaxBytesForLevelBase:           new(uint64(128 << 20)),
			MaxBytesForLevelMultiplier:     new(12.5),
			Level0FileNumCompactionTrigger: new(8),
			Level0SlowdownWritesTrigger:    new(24),
			Level0StopWritesTrigger:        new(48),
		},
		Compression: CompressionSettings{Type: new(COMPRESSION_ZSTD)},
		TTL:         new(uint64(86400)),
	}); err != nil {
		t.Fatalf("set cf options: %v", err)
	}
	if err = db.SetCFOptions(4, MutableCFOptions{
		Compression: CompressionSettings{PerLevel: []Compression{COMPRESSION_NO, COMPRESSION_LZ4, COMPRESSION_ZSTD}},
	}); err != nil {
		t.Fatalf("set cf compression levels: %v", err)
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write after set cf options: %v", err)
	}
	if err = db.SetCFOptions(200, MutableCFOptions{Compression: CompressionSettings{Type: new(COMPRESSION_LZ4)}}); err == nil {
		t.Fatal("set cf options out of range: expected error, got nil")
	}
	if err = db.SetCFOptions(3, MutableCFOptions{Compression: CompressionSettings{Type: new(Compression(99))}}); err == nil {
		t.Fatal("set cf options unknown compression: expected error, got nil")
	}
}

func TestSetCFOptionsCompressionChange(t *testing.T) {
	var opts = testDatabaseOptions(t)
	opts.Rocks.ColumnFamilies[3].Compression.PerLevel = []Compression{
		COMPRESSION_LZ4, COMPRESSION_LZ4, COMPRESSION_LZ4,
	}
	var db, err = NewRocksDB(context.Background(), opts)
	if err != nil {
		t.Fatalf("new rocksdb: %v", err)
	}
	var first = fmt.Appendf(nil, "first:%s", bytes.Repeat([]byte("a"), 8<<10))
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: first}); err != nil {
		t.Fatalf("write k1: %v", err)
	}
	db.Close()
	if db, err = NewRocksDB(context.Background(), opts); err != nil {
		t.Fatalf("reopen rocksdb: %v", err)
	}
	t.Cleanup(db.Close)
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read k1 from sst: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, first) {
		t.Fatalf("k1 from sst = %d bytes, want %d", len(got), len(first))
	}
	single.Close()
	if err = db.SetCFOptions(3, MutableCFOptions{
		Compression: CompressionSettings{
			Type:     new(COMPRESSION_ZSTD),
			PerLevel: []Compression{COMPRESSION_ZSTD, COMPRESSION_ZSTD, COMPRESSION_ZSTD},
		},
	}); err != nil {
		t.Fatalf("set cf compression: %v", err)
	}
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read k1 after compression change: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, first) {
		t.Fatalf("k1 after compression change = %d bytes, want %d", len(got), len(first))
	}
	single.Close()
	var second = fmt.Appendf(nil, "second:%s", bytes.Repeat([]byte("b"), 8<<10))
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k2"), Value: second}); err != nil {
		t.Fatalf("write k2: %v", err)
	}
	for key, want := range map[string][]byte{"k1": first, "k2": second} {
		if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte(key), Snapshot: nil}); err != nil {
			t.Fatalf("read %s after compression change: %v", key, err)
		}
		if got := single.Read(); !bytes.Equal(got, want) {
			t.Fatalf("%s after compression change = %d bytes, want %d", key, len(got), len(want))
		}
		single.Close()
	}
}

func TestTableBlockSize(t *testing.T) {
	var opts = testDatabaseOptions(t)
	opts.Rocks.ColumnFamilies[3].Table.BlockSize = new(uint64(16 << 10))
	var db, err = NewRocksDB(context.Background(), opts)
	if err != nil {
		t.Fatalf("new rocksdb with block size: %v", err)
	}
	t.Cleanup(db.Close)
	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write: %v", err)
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v1")) {
		t.Fatalf("k1 = %q, want %q", got, "v1")
	}
	single.Close()
}

func TestSetCFOptionsAppliedViaStats(t *testing.T) {
	var db = testDatabase(t)
	var err error
	var value = bytes.Repeat([]byte("v"), 8<<10)
	for i := range 64 {
		if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: fmt.Appendf(nil, "k%d", i), Value: value}); err != nil {
			t.Fatalf("write with default options: %v", err)
		}
	}
	var stats *Stats
	if stats, err = db.Stats(); err != nil {
		t.Fatalf("stats with default options: %v", err)
	}
	var cfStats = stats.ColumnFamilies[3]
	if cfStats.TotalSSTFilesSize != 0 {
		t.Fatalf("total sst files size = %d, want 0 with default 4MB write buffer", cfStats.TotalSSTFilesSize)
	}
	var files uint64
	for _, level := range cfStats.NumFilesAtLevel {
		files += level
	}
	if files != 0 {
		t.Fatalf("num files at levels = %d, want 0 with default 4MB write buffer", files)
	}

	if err = db.SetCFOptions(3, MutableCFOptions{
		Memtable: MutableMemtableOptions{WriteBufferSize: new(uint64(64 << 10))},
	}); err != nil {
		t.Fatalf("set cf write buffer size: %v", err)
	}
	for i := range 64 {
		if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: fmt.Appendf(nil, "s%d", i), Value: value}); err != nil {
			t.Fatalf("write after write buffer size change: %v", err)
		}
	}
	if stats, err = db.Stats(); err != nil {
		t.Fatalf("stats after write buffer size change: %v", err)
	}
	cfStats = stats.ColumnFamilies[3]
	if cfStats.TotalSSTFilesSize == 0 {
		t.Fatal("total sst files size = 0, want > 0 after write buffer size change")
	}
	files = 0
	for _, level := range cfStats.NumFilesAtLevel {
		files += level
	}
	if files == 0 {
		t.Fatal("num files at levels = 0, want > 0 after write buffer size change")
	}
	var single *SingleData
	for _, key := range []string{"k0", "s0", "k63", "s63"} {
		if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte(key), Snapshot: nil}); err != nil {
			t.Fatalf("read %s after flush: %v", key, err)
		}
		if got := single.Read(); !bytes.Equal(got, value) {
			t.Fatalf("%s after flush = %d bytes, want %d", key, len(got), len(value))
		}
		single.Close()
	}
}

func TestAutoIncrement(t *testing.T) {
	var db = testDatabase(t)
	var key1 = make([]byte, 8)
	binary.LittleEndian.PutUint64(key1, 1)
	var key2 = make([]byte, 8)
	binary.LittleEndian.PutUint64(key2, 2)
	var id uint64
	var err error
	for _, want := range []uint64{1, 2, 3} {
		if id, err = db.AutoIncrement(2, 0, 0, key1); err != nil {
			t.Fatalf("auto increment key1: %v", err)
		}
		if id != want {
			t.Fatalf("auto increment key1 = %d, want %d", id, want)
		}
	}
	for _, want := range []uint64{1, 2} {
		if id, err = db.AutoIncrement(2, 0, 0, key2); err != nil {
			t.Fatalf("auto increment key2: %v", err)
		}
		if id != want {
			t.Fatalf("auto increment key2 = %d, want %d", id, want)
		}
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 2, Reader: 0, Key: key1, Snapshot: nil}); err != nil {
		t.Fatalf("read counter: %v", err)
	}
	var raw = single.Read()
	single.Close()
	if len(raw) != 8 || binary.LittleEndian.Uint64(raw) != 3 {
		t.Fatalf("stored counter = %v, want little endian 3", raw)
	}
}

func TestAutoIncrementConcurrent(t *testing.T) {
	var db = testDatabase(t)
	const goroutinesCount = 8
	const incrementsPerGoroutine = 100
	var key = make([]byte, 8)
	binary.LittleEndian.PutUint64(key, 1)
	var ids = make(chan uint64, goroutinesCount*incrementsPerGoroutine)
	var wg sync.WaitGroup
	var increment = func() {
		defer wg.Done()
		var id uint64
		var err error
		for range incrementsPerGoroutine {
			if id, err = db.AutoIncrement(2, 0, 0, key); err != nil {
				t.Errorf("auto increment: %v", err)
				return
			}
			ids <- id
		}
	}
	wg.Add(goroutinesCount)
	for range goroutinesCount {
		go increment()
	}
	wg.Wait()
	close(ids)
	var unique = make(map[uint64]struct{}, goroutinesCount*incrementsPerGoroutine)
	for id := range ids {
		if _, ok := unique[id]; ok {
			t.Fatalf("duplicated id %d", id)
		}
		if id == 0 || id > goroutinesCount*incrementsPerGoroutine {
			t.Fatalf("id %d out of range 1..%d", id, goroutinesCount*incrementsPerGoroutine)
		}
		unique[id] = struct{}{}
	}
	if len(unique) != goroutinesCount*incrementsPerGoroutine {
		t.Fatalf("unique ids = %d, want %d", len(unique), goroutinesCount*incrementsPerGoroutine)
	}
	var single, err = db.Read(&ReadOptions{CF: 2, Reader: 0, Key: key, Snapshot: nil})
	if err != nil {
		t.Fatalf("read counter: %v", err)
	}
	var raw = single.Read()
	single.Close()
	if len(raw) != 8 || binary.LittleEndian.Uint64(raw) != goroutinesCount*incrementsPerGoroutine {
		t.Fatalf("stored counter = %v, want little endian %d", raw, goroutinesCount*incrementsPerGoroutine)
	}
}

func TestConcurrentReadWrite(t *testing.T) {
	var db = testDatabase(t)
	var err error
	var seed = make([]WriteBatchOptions, 0, 100)
	for i := range 50 {
		seed = append(seed,
			WriteBatchOptions{Key: fmt.Appendf(nil, "k%02d", i), Value: fmt.Appendf(nil, "v%d", i), CF: 3, Operation: OPERATION_PUT},
			WriteBatchOptions{Key: fmt.Appendf(nil, "k%02d", i), Value: fmt.Appendf(nil, "v%d", i), CF: 4, Operation: OPERATION_PUT},
		)
	}
	if err = db.WriteBatch(0, seed); err != nil {
		t.Fatalf("seed write batch: %v", err)
	}

	var wg sync.WaitGroup
	var write = func(id int) {
		defer wg.Done()
		var err error
		for i := range 100 {
			var cf uint8 = 3
			if (id+i)%2 == 0 {
				cf = 4
			}
			if err = db.WriteBatch(0, []WriteBatchOptions{{
				Key:       fmt.Appendf(nil, "k%02d", i%50),
				Value:     fmt.Appendf(nil, "v-%d-%d", id, i),
				CF:        cf,
				Operation: OPERATION_PUT,
			}}); err != nil {
				t.Errorf("write batch: %v", err)
				return
			}
		}
	}
	var read = func() {
		defer wg.Done()
		var err error
		for i := range 100 {
			var single *SingleData
			if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: fmt.Appendf(nil, "k%02d", i%50), Snapshot: nil}); err != nil {
				t.Errorf("read: %v", err)
				return
			}
			single.Close()
			if i%10 == 0 {
				var all *MultipleData
				if all, err = db.ReadAll(&ReadAllOptions{CF: 4, Limit: 10}); err != nil {
					t.Errorf("read all: %v", err)
					return
				}
				all.Close()
			}
		}
	}
	wg.Add(8)
	for id := range 4 {
		go write(id)
	}
	for range 4 {
		go read()
	}
	wg.Wait()
}

func TestErrorPaths(t *testing.T) {
	var db = testDatabase(t)
	var err error

	if _, err = NewRocksDB(context.Background(), DatabaseOptions{}); err == nil {
		t.Fatalf("new rocksdb empty path: expected error, got nil")
	}
	if _, err = db.Read(&ReadOptions{CF: 99, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err == nil {
		t.Fatalf("read invalid cf: expected error, got nil")
	}
	if _, err = db.Read(&ReadOptions{CF: 3, Reader: 99, Key: []byte("k1"), Snapshot: nil}); err == nil {
		t.Fatalf("read invalid reader: expected error, got nil")
	}
	if _, err = db.ReadAll(&ReadAllOptions{CF: 99}); err == nil {
		t.Fatalf("read all invalid cf: expected error, got nil")
	}
	if _, err = db.ReadAll(&ReadAllOptions{CF: 3, Reader: 99}); err == nil {
		t.Fatalf("read all invalid reader: expected error, got nil")
	}
	if _, err = db.ReadBatchSingle(&ReadBatchSingleOptions{Keys: [][]byte{[]byte("k1")}, Cf: 99}); err == nil {
		t.Fatalf("read batch single invalid cf: expected error, got nil")
	}
	if _, err = db.ReadBatchSingle(&ReadBatchSingleOptions{Keys: [][]byte{[]byte("k1")}, Cf: 3, Reader: 99}); err == nil {
		t.Fatalf("read batch single invalid reader: expected error, got nil")
	}
	if _, err = db.ReadBatchMultiple(&ReadBatchMultipleOptions{Keys: [][]byte{[]byte("k1")}, CFs: []uint8{99}}); err == nil {
		t.Fatalf("read batch multiple invalid cf: expected error, got nil")
	}
	if _, err = db.ReadBatchMultiple(&ReadBatchMultipleOptions{Keys: [][]byte{[]byte("k1")}, CFs: []uint8{3}, Reader: 99}); err == nil {
		t.Fatalf("read batch multiple invalid reader: expected error, got nil")
	}
	if err = db.Write(&WriteOptions{CF: 99, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err == nil {
		t.Fatalf("write invalid cf: expected error, got nil")
	}
	if err = db.Write(&WriteOptions{CF: 3, Writer: 99, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err == nil {
		t.Fatalf("write invalid writer: expected error, got nil")
	}
	if err = db.WriteBatch(99, []WriteBatchOptions{
		{Key: []byte("k1"), Value: []byte("v1"), CF: 3, Operation: OPERATION_PUT},
	}); err == nil {
		t.Fatalf("write batch invalid writer: expected error, got nil")
	}
	if err = db.WriteBatch(0, []WriteBatchOptions{
		{Key: []byte("k1"), Value: []byte("v1"), CF: 99, Operation: OPERATION_PUT},
	}); err == nil {
		t.Fatalf("write batch invalid cf: expected error, got nil")
	}
	if _, err = db.AutoIncrement(99, 0, 0, []byte("ids")); err == nil {
		t.Fatalf("auto increment invalid cf: expected error, got nil")
	}
	if err = db.DropAndRecreateCF(99); err == nil {
		t.Fatalf("drop and recreate invalid cf: expected error, got nil")
	}

	if err = db.Write(&WriteOptions{CF: 3, Writer: 0, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); err != nil {
		t.Fatalf("write after errors: %v", err)
	}
	var single *SingleData
	if single, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1"), Snapshot: nil}); err != nil {
		t.Fatalf("read after errors: %v", err)
	}
	if got := single.Read(); !bytes.Equal(got, []byte("v1")) {
		t.Fatalf("value after errors = %q, want v1", got)
	}
	single.Close()
}

func TestReadAllCursorReverse(t *testing.T) {
	var db = testDatabase(t)
	seedWriteBatchKeys(t, db, 3)
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Reverse: true, Cursor: []byte("k4")})
	assertKV(t, keys, values,
		[][]byte{[]byte("k3"), []byte("k2"), []byte("k1")},
		[][]byte{[]byte("v3"), []byte("v2"), []byte("v1")})

	keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Reverse: true, Cursor: []byte("k4"), Limit: 2})
	assertKV(t, keys, values,
		[][]byte{[]byte("k3"), []byte("k2")},
		[][]byte{[]byte("v3"), []byte("v2")})

	keys, values = readAllKV(t, db, &ReadAllOptions{CF: 3, ReturnKeys: true, Reverse: true, Cursor: []byte("k4"), Offset: 1})
	assertKV(t, keys, values,
		[][]byte{[]byte("k2"), []byte("k1")},
		[][]byte{[]byte("v2"), []byte("v1")})

	var data, err = db.ReadAll(&ReadAllOptions{CF: 3, ReturnKeys: true, Reverse: true, Cursor: []byte("zz")})
	if err == nil {
		data.Close()
		t.Fatalf("reverse with missing cursor: want error, got data")
	}
	if !strings.Contains(err.Error(), "cursor key not found") {
		t.Fatalf("reverse with missing cursor: err = %v, want cursor key not found", err)
	}
}

func TestReadAllPrefixWindow(t *testing.T) {
	var db = testDatabase(t)
	var batch = []WriteBatchOptions{
		{CF: 6, Operation: OPERATION_PUT, Key: []byte("aa1"), Value: []byte("v1")},
		{CF: 6, Operation: OPERATION_PUT, Key: []byte("aa2"), Value: []byte("v2")},
		{CF: 6, Operation: OPERATION_PUT, Key: []byte("aa9"), Value: []byte("v9")},
		{CF: 6, Operation: OPERATION_PUT, Key: []byte("ab"), Value: []byte("vab")},
		{CF: 6, Operation: OPERATION_PUT, Key: []byte("bb1"), Value: []byte("vb")},
		{CF: 6, Operation: OPERATION_PUT, Key: []byte("\xff\xffz"), Value: []byte("vz")},
		{CF: 7, Operation: OPERATION_PUT, Key: u64le(0x0000000100000001), Value: []byte("u1")},
		{CF: 7, Operation: OPERATION_PUT, Key: u64le(0x0000000100000002), Value: []byte("u2")},
		{CF: 7, Operation: OPERATION_PUT, Key: u64le(0x00000001ffffffff), Value: []byte("umax")},
		{CF: 7, Operation: OPERATION_PUT, Key: u64le(0x0000000200000001), Value: []byte("uother")},
	}
	var err error
	if err = db.WriteBatch(0, batch); err != nil {
		t.Fatalf("seed prefix window: %v", err)
	}
	var keys, values [][]byte
	for _, reader := range []uint8{0, 1} {
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Prefix: []byte("aa")})
		assertKV(t, keys, values,
			[][]byte{[]byte("aa1"), []byte("aa2"), []byte("aa9")},
			[][]byte{[]byte("v1"), []byte("v2"), []byte("v9")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Reverse: true, Prefix: []byte("aa9")})
		assertKV(t, keys, values,
			[][]byte{[]byte("aa9"), []byte("aa2"), []byte("aa1")},
			[][]byte{[]byte("v9"), []byte("v2"), []byte("v1")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Prefix: []byte("aa2xyz")})
		assertKV(t, keys, values, [][]byte{[]byte("aa9")}, [][]byte{[]byte("v9")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Reverse: true, Prefix: []byte("\xff\xffz")})
		assertKV(t, keys, values, [][]byte{[]byte("\xff\xffz")}, [][]byte{[]byte("vz")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Reverse: true, Prefix: []byte("aa\xff\xff\xff")})
		assertKV(t, keys, values,
			[][]byte{[]byte("aa9"), []byte("aa2"), []byte("aa1")},
			[][]byte{[]byte("v9"), []byte("v2"), []byte("v1")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Prefix: []byte("ac")})
		if len(keys) != 0 || len(values) != 0 {
			t.Fatalf("empty window: got %q / %q, want empty", keys, values)
		}
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Prefix: []byte("a")})
		assertKV(t, keys, values,
			[][]byte{[]byte("aa1"), []byte("aa2"), []byte("aa9"), []byte("ab"), []byte("bb1"), []byte("\xff\xffz")},
			[][]byte{[]byte("v1"), []byte("v2"), []byte("v9"), []byte("vab"), []byte("vb"), []byte("vz")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Prefix: []byte("aa1"), Cursor: []byte("aa1")})
		assertKV(t, keys, values, [][]byte{[]byte("aa2"), []byte("aa9")}, [][]byte{[]byte("v2"), []byte("v9")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 6, Reader: reader, ReturnKeys: true, Reverse: true, Prefix: []byte("aa9"), Cursor: []byte("aa9")})
		assertKV(t, keys, values, [][]byte{[]byte("aa2"), []byte("aa1")}, [][]byte{[]byte("v2"), []byte("v1")})
	}

	var u64Prefix = u64le(0x0000000100000001)
	var u64Top = u64le(0x00000001ffffffff)
	for _, reader := range []uint8{0, 1} {
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 7, Reader: reader, ReturnKeys: true, Prefix: u64Prefix})
		assertKV(t, keys, values,
			[][]byte{u64le(0x0000000100000001), u64le(0x0000000100000002), u64le(0x00000001ffffffff)},
			[][]byte{[]byte("u1"), []byte("u2"), []byte("umax")})
		keys, values = readAllKV(t, db, &ReadAllOptions{CF: 7, Reader: reader, ReturnKeys: true, Reverse: true, Prefix: u64Top})
		assertKV(t, keys, values,
			[][]byte{u64le(0x00000001ffffffff), u64le(0x0000000100000002), u64le(0x0000000100000001)},
			[][]byte{[]byte("umax"), []byte("u2"), []byte("u1")})
	}
}

func testDatabase(t *testing.T) *DB {
	t.Helper()
	var db, err = NewRocksDB(context.Background(), testDatabaseOptions(t))
	if err != nil {
		t.Fatalf("new rocksdb: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func readAllKV(t *testing.T, db *DB, opts *ReadAllOptions) ([][]byte, [][]byte) {
	t.Helper()
	var data, err = db.ReadAll(opts)
	if err != nil {
		t.Fatalf("read all: %v", err)
	}
	defer data.Close()
	var keys, values [][]byte
	for key, value := range data.Iter() {
		keys = append(keys, append([]byte(nil), key...))
		values = append(values, append([]byte(nil), value...))
	}
	return keys, values
}

func assertKV(t *testing.T, keys, values, wantKeys, wantValues [][]byte) {
	t.Helper()
	if len(keys) != len(wantKeys) || len(values) != len(wantValues) {
		t.Fatalf("got %d pairs (%q / %q), want %d (%q / %q)",
			len(keys), keys, values, len(wantKeys), wantKeys, wantValues)
	}
	for i := range wantKeys {
		if !bytes.Equal(keys[i], wantKeys[i]) {
			t.Fatalf("key %d = %q, want %q", i, keys[i], wantKeys[i])
		}
		if !bytes.Equal(values[i], wantValues[i]) {
			t.Fatalf("value %d = %q, want %q", i, values[i], wantValues[i])
		}
	}
}

func testDatabaseOptions(t *testing.T) DatabaseOptions {
	t.Helper()
	return DatabaseOptions{
		Path:              t.TempDir(),
		ArenaIntitialSize: 4 << 20,
		ArenaTTL:          5,
		Rocks: RocksDBOptions{
			Writers: []WriterOptions{DefaultWriter},
			Readers: []ReaderOptions{DefaultReader, DefaultPrefixReader},
			ColumnFamilies: []ColumnFamilyOptions{
				ColumnFamilyOptions{Name: "migrations", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
				ColumnFamilyOptions{Name: "next_ids", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
				ColumnFamilyOptions{Name: "tests1"}.WithDefaults(),
				ColumnFamilyOptions{Name: "tests2"}.WithDefaults(),
				ColumnFamilyOptions{Name: "tests3"}.WithDefaults(),
				ColumnFamilyOptions{Name: "tests_pfx", PrefixLen: 2}.WithDefaults(),
				ColumnFamilyOptions{Name: "tests_pfx_u64", ComparatorType: COMPARATOR_U64_LE, PrefixLen: 4, PrefixOffset: 4}.WithDefaults(),
			},
		}.WithDefaults(),
	}
}

func seedWriteBatchKeys(t *testing.T, db *DB, cf uint8) {
	t.Helper()
	var opts = make([]WriteBatchOptions, 0, 5)
	for i := range 5 {
		opts = append(opts, WriteBatchOptions{
			Key:       fmt.Appendf(nil, "k%d", i+1),
			Value:     fmt.Appendf(nil, "v%d", i+1),
			CF:        cf,
			Operation: OPERATION_PUT,
		})
	}
	var err error
	if err = db.WriteBatch(0, opts); err != nil {
		t.Fatalf("seed write batch: %v", err)
	}
}

func u64le(v uint64) []byte {
	var b = make([]byte, 8)
	binary.LittleEndian.PutUint64(b, v)
	return b
}

func TestWriterExtendedOptionsWrite(t *testing.T) {
	var opts = testDatabaseOptions(t)
	opts.Rocks.Writers = append(opts.Rocks.Writers, WriterOptions{
		Sync:                        new(false),
		IgnoreMissingColumnFamilies: new(true),
		MemtableInsertHintPerBatch:  new(true),
		RateLimiterPriority:         new(RATE_LIMITER_IO_USER),
		ProtectionBytesPerKey:       new(uint64(8)),
	})
	var db, err = NewRocksDB(context.Background(), opts)
	if err != nil {
		t.Fatalf("new rocksdb with extended writer: %v", err)
	}
	t.Cleanup(db.Close)
	var werr error
	if werr = db.Write(&WriteOptions{CF: 3, Writer: 1, Operation: OPERATION_PUT, Key: []byte("k1"), Value: []byte("v1")}); werr != nil {
		t.Fatalf("write with extended writer: %v", werr)
	}
	var data *SingleData
	if data, err = db.Read(&ReadOptions{CF: 3, Reader: 0, Key: []byte("k1")}); err != nil {
		t.Fatalf("read back: %v", err)
	}
	var value = data.Read()
	if !bytes.Equal(value, []byte("v1")) {
		t.Fatalf("read back = %q, want v1", value)
	}
	data.Close()
}
