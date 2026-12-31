//go:build cgo

package rocksdb

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestIterKeys(t *testing.T) {
	var arena, err = newArena(96, 3)
	if err != nil {
		t.Fatalf("new arena: %v", err)
	}
	defer arena.destroy()

	var records = [][]byte{
		bytes.Repeat([]byte{7}, 81),
		bytes.Repeat([]byte{5}, 40),
		bytes.Repeat([]byte{9}, 160),
		[]byte("tail!"),
	}
	for _, record := range records {
		if err = arena.appendRecord(record); err != nil {
			t.Fatalf("append record: %v", err)
		}
	}

	var data = &MultipleData{returnKeys: true, arena: arena}
	var keys, values [][]byte
	for key, value := range data.Iter() {
		keys = append(keys, key)
		values = append(values, value)
	}
	if len(keys) != 2 || len(values) != 2 {
		t.Fatalf("got %d pairs, want 2", len(keys))
	}
	for i, wantKey := range [][]byte{records[0], records[2]} {
		if !bytes.Equal(keys[i], wantKey) {
			t.Fatalf("key %d mismatch", i)
		}
	}
	for i, wantValue := range [][]byte{records[1], records[3]} {
		if !bytes.Equal(values[i], wantValue) {
			t.Fatalf("value %d mismatch", i)
		}
	}
}

func TestIterValuesOnly(t *testing.T) {
	var arena, err = newArena(96, 3)
	if err != nil {
		t.Fatalf("new arena: %v", err)
	}
	defer arena.destroy()

	var records = [][]byte{
		bytes.Repeat([]byte{7}, 81),
		bytes.Repeat([]byte{9}, 160),
		[]byte("tail!"),
	}
	for _, record := range records {
		if err = arena.appendRecord(record); err != nil {
			t.Fatalf("append record: %v", err)
		}
	}

	var data = &MultipleData{returnKeys: false, arena: arena}
	var values [][]byte
	for _, value := range data.Iter() {
		values = append(values, value)
	}
	if len(values) != len(records) {
		t.Fatalf("got %d values, want %d", len(values), len(records))
	}
	for i, want := range records {
		if !bytes.Equal(values[i], want) {
			t.Fatalf("value %d mismatch", i)
		}
	}
}

func TestSingleDataReadEmpty(t *testing.T) {
	var arena, err = newArena(96, 3)
	if err != nil {
		t.Fatalf("new arena: %v", err)
	}
	defer arena.destroy()
	var data = &SingleData{
		arena: arena,
	}
	if v := data.Read(); v != nil {
		t.Fatalf("read on empty arena must return nil, got %d bytes", len(v))
	}
}

func TestReaderExtendedOptionsRead(t *testing.T) {
	var opts = testDatabaseOptions(t)
	opts.Rocks.Readers = append(opts.Rocks.Readers, ReaderOptions{
		FillCache:                        new(false),
		VerifyChecksums:                  new(true),
		PinData:                          new(true),
		AdaptiveReadahead:                new(true),
		AutoReadaheadSize:                new(true),
		BackgroundPurgeOnIteratorCleanup: new(true),
		AutoRefreshIteratorWithSnapshot:  new(true),
		OptimizeMultiGetForIO:            new(true),
		IgnoreRangeDeletions:             new(true),
		Deadline:                         new(uint64(time.Now().Add(5 * time.Minute).UnixMicro())),
		IOTimeout:                        new(uint64(time.Now().Add(5 * time.Minute).UnixMicro())),
		ReadaheadSize:                    new(uint64(1 << 20)),
		ValueSizeSoftLimit:               new(uint64(1 << 30)),
		MaxSkippableInternalKeys:         new(uint64(1000)),
		MergeOperandCountThreshold:       new(uint64(1000)),
		ReadTier:                         new(READ_TIER_READ_ALL),
		RateLimiterPriority:              new(RATE_LIMITER_IO_USER),
	})
	var db, err = NewRocksDB(context.Background(), opts)
	if err != nil {
		t.Fatalf("new rocksdb with extended reader: %v", err)
	}
	t.Cleanup(db.Close)
	seedWriteBatchKeys(t, db, 3)
	readAllKV(t, db, &ReadAllOptions{CF: 3, Reader: 2, ReturnKeys: true})
	var iter *Iterator
	if iter, err = db.NewIter(&IteratorOptions{CF: 3, Reader: 2}); err != nil {
		t.Fatalf("iter with extended reader: %v", err)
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
