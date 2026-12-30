//go:build cgo

package rocksdb

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

func TestMigrationSameNameComparatorChange(t *testing.T) {
	runSameNameMigration(t, nil)
}

func TestMigrationDiffNameComparatorChange(t *testing.T) {
	var path = runDiffNameMigration(t, nil, false)
	var db = mustOpen(t, migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, nil))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "renamed data")
}

func TestMigrationDiffNameDisposesPreexistingTarget(t *testing.T) {
	var path = runDiffNameMigration(t, nil, true)
	var db = mustOpen(t, migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, nil))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "target after rename over pre-existing cf")
}

func TestMigrationIdempotentReopen(t *testing.T) {
	var path = runSameNameMigration(t, nil)
	var db = mustOpen(t, migSameNameReopenOptions(path))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "idempotent reopen")
}

func TestMigrationDiffNameIdempotentReopen(t *testing.T) {
	var path = runDiffNameMigration(t, nil, false)
	var db = mustOpen(t, migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
	}))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "idempotent diff-name reopen")
}

func TestMigrationSameNameSameComparatorSkips(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 20, OPERATION_PUT)
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "data", TargetName: "data", ComparatorType: COMPARATOR_U64_LE},
	})
	var reopened = mustOpen(t, second)
	defer reopened.Close()
	assertCFContents(t, reopened, 1, 20, "identity skip")
}

func TestMigrationLegacyEntryWithoutOldCF(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "gone"}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 20, OPERATION_PUT)
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "gone"}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "gone", TargetName: "gone", ComparatorType: 0},
	})
	var reopened = mustOpen(t, second)
	defer reopened.Close()
	assertCFContents(t, reopened, 1, 20, "no old cf")
}

func TestMigrationCrashOldPlusPartialMid(t *testing.T) {
	var path = runSameNameMigration(t, func(step string) error {
		if step == "mid_copy_done" {
			return fmt.Errorf("simulated crash: mid copy done")
		}
		return nil
	})
	var db = mustOpen(t, migSameNameReopenOptions(path))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "recovered after mid crash")
}

func TestMigrationDiffNameCrashMidCopy(t *testing.T) {
	var path = runDiffNameMigration(t, func(step string) error {
		if step == "mid_copy_done" {
			return fmt.Errorf("simulated crash: mid copy done")
		}
		return nil
	}, false)
	var db = mustOpen(t, migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
	}))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "diff-name recovered after mid crash")
}

func TestMigrationCrashAfterOldDropped(t *testing.T) {
	var path = runSameNameMigration(t, func(step string) error {
		if step == "old_dropped" {
			return fmt.Errorf("simulated crash: old dropped")
		}
		return nil
	})
	var db = mustOpen(t, migSameNameReopenOptions(path))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "recovered after old dropped")
}

func TestMigrationDiffNameCrashAfterOldDropped(t *testing.T) {
	var path = runDiffNameMigration(t, func(step string) error {
		if step == "old_dropped" {
			return fmt.Errorf("simulated crash: old dropped")
		}
		return nil
	}, false)
	var db = mustOpen(t, migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
	}))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "diff-name recovered after old dropped")
}

func TestMigrationCrashMidPlusPartialTarget(t *testing.T) {
	var path = runSameNameMigration(t, func(step string) error {
		if step == "target_copy_done" {
			return fmt.Errorf("simulated crash: target copy done")
		}
		return nil
	})
	var db = mustOpen(t, migSameNameReopenOptions(path))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "recovered after target copy crash")
}

func TestMigrationCrashAfterTargetCreated(t *testing.T) {
	var path = runSameNameMigration(t, func(step string) error {
		if step == "target_created" {
			return fmt.Errorf("simulated crash: target created")
		}
		return nil
	})
	var db = mustOpen(t, migSameNameReopenOptions(path))
	defer db.Close()
	assertCFContents(t, db, 1, 20, "recovered after target created")
}

func TestMigrationMergeOperands(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "merge_cf", MergeFactory: concatMergeFactory()}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 1, OPERATION_PUT)
	seedCF(t, db, 1, 2, OPERATION_MERGE)
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: 1, Reader: 0, ReturnKeys: true})
	if len(keys) != 2 || string(values[0]) != "v1|v1" || string(values[1]) != "v2" {
		t.Fatalf("merge read before migration: %q / %q", values, keys)
	}
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "merge_cf", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "merge_cf", TargetName: "merge_cf", ComparatorType: 0, MergeFactory: concatMergeFactory()},
	})
	var migrated = mustOpen(t, second)
	defer migrated.Close()
	var mKeys, mValues = readAllKV(t, migrated, &ReadAllOptions{CF: 1, Reader: 0, ReturnKeys: true})
	if len(mKeys) != 2 || string(mKeys[0]) != string(leKey(1)) || string(mKeys[1]) != string(leKey(2)) {
		t.Fatalf("migrated keys: %v", mKeys)
	}
	if string(mValues[0]) != "v1|v1" || string(mValues[1]) != "v2" {
		t.Fatalf("migrated merged values = %q, want [v1|v1 v2]", mValues)
	}
}

func TestMigrationTwoLegacyEntries(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "old_data"}.WithDefaults(),
		ColumnFamilyOptions{Name: "other_old"}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 20, OPERATION_PUT)
	seedCF(t, db, 2, 20, OPERATION_PUT)
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "other", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
		{Name: "other_old", TargetName: "other", ComparatorType: 0},
	})
	var migrated = mustOpen(t, second)
	defer migrated.Close()
	assertCFContents(t, migrated, 1, 20, "first target")
	assertCFContents(t, migrated, 2, 20, "second target")
}

func TestMigrationTwoLegacyEntriesSameName(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "old_data"}.WithDefaults(),
		ColumnFamilyOptions{Name: "data"}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 20, OPERATION_PUT)
	seedCF(t, db, 2, 20, OPERATION_PUT)
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
		{Name: "data", TargetName: "data", ComparatorType: 0},
	})
	var migrated = mustOpen(t, second)
	defer migrated.Close()
	assertCFContents(t, migrated, 1, 20, "first target")
	assertCFContents(t, migrated, 2, 20, "same-name target")
}

func TestMigrationTwoLegacyEntriesCrashBetween(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "old_data"}.WithDefaults(),
		ColumnFamilyOptions{Name: "other_old"}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 20, OPERATION_PUT)
	seedCF(t, db, 2, 20, OPERATION_PUT)
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "other", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
		{Name: "other_old", TargetName: "other", ComparatorType: 0},
	})
	var midCopies int
	testMigrationHook = func(step string) error {
		if step == "mid_copy_done" {
			midCopies++
			if midCopies == 2 {
				return fmt.Errorf("simulated crash: second entry mid copy done")
			}
		}
		return nil
	}
	t.Cleanup(func() { testMigrationHook = nil })
	if _, err := NewRocksDB(t.Context(), second); err == nil {
		t.Fatal("open with failing migration hook: expected error, got nil")
	}
	testMigrationHook = nil
	var reopened = mustOpen(t, second)
	defer reopened.Close()
	assertCFContents(t, reopened, 1, 20, "first target after restart")
	assertCFContents(t, reopened, 2, 20, "second target after restart")
}

func TestMigrationLeftoverIntermediateError(t *testing.T) {
	var path = runSameNameMigration(t, func(step string) error {
		if step == "target_copy_done" {
			return fmt.Errorf("simulated crash: target copy done")
		}
		return nil
	})
	var _, err = NewRocksDB(t.Context(), migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, nil))
	if err == nil {
		t.Fatal("reopen with unclaimed intermediate: expected error, got nil")
	}
	var want = migrationCFNamePrefix + "data"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not mention leftover CF %q", err, want)
	}
}

func TestMigrationUnclaimedIntermediateError(t *testing.T) {
	var path = runSameNameMigration(t, func(step string) error {
		if step == "old_dropped" {
			return fmt.Errorf("simulated crash: old dropped")
		}
		return nil
	})
	var _, err = NewRocksDB(t.Context(), migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "other"}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "gone", TargetName: "other", ComparatorType: 0},
	}))
	if err == nil {
		t.Fatal("unclaimed intermediate with other legacy entries: expected error, got nil")
	}
	var want = migrationCFNamePrefix + "data"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not mention leftover CF %q", err, want)
	}
}

func TestMigrationUnknownCFError(t *testing.T) {
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "extra"}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	db.Close()
	var _, err = NewRocksDB(t.Context(), migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "main"}.WithDefaults(),
	}, nil))
	if err == nil {
		t.Fatal("reopen without manifest cf: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "extra") {
		t.Fatalf("error %q does not mention unknown cf %q", err, "extra")
	}
}

func TestLegacyValidationErrors(t *testing.T) {
	var ok = []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
		ColumnFamilyOptions{Name: "other"}.WithDefaults(),
	}
	var cases = []struct {
		name  string
		rocks RocksDBOptions
		want  string
	}{
		{
			name:  "empty old name",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: "", TargetName: "data"}}},
			want:  "old name can't be empty",
		},
		{
			name:  "default old name",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: "default", TargetName: "data"}}},
			want:  `old name can't be "default"`,
		},
		{
			name:  "reserved old name",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: migrationCFNamePrefix + "x", TargetName: "data"}}},
			want:  "reserved prefix",
		},
		{
			name:  "reserved slice name",
			rocks: RocksDBOptions{ColumnFamilies: []ColumnFamilyOptions{ColumnFamilyOptions{Name: migrationCFNamePrefix + "x"}.WithDefaults()}, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: "data", TargetName: "data"}}},
			want:  "reserved prefix",
		},
		{
			name:  "empty target name",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: "data"}}},
			want:  "target name can't be empty",
		},
		{
			name:  "target not in slice",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: "data", TargetName: "nowhere"}}},
			want:  "not present in ColumnFamilies",
		},
		{
			name: "duplicate old names",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{
				{Name: "data", TargetName: "data"},
				{Name: "data", TargetName: "other"},
			}},
			want: "duplicate old name",
		},
		{
			name: "duplicate targets",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{
				{Name: "data", TargetName: "other"},
				{Name: "other", TargetName: "other"},
			}},
			want: "duplicate target",
		},
		{
			name:  "old name collides with slice",
			rocks: RocksDBOptions{ColumnFamilies: ok, LegacyColumnFamilies: []LegacyColumnFamilyOptions{{Name: "data", TargetName: "other"}}},
			want:  "collides with column family",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var rocks = tc.rocks
			var err = validateLegacyColumnFamilies(&rocks)
			if err == nil {
				t.Fatalf("expected error %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func runDiffNameMigration(t *testing.T, hook func(step string) error, extraTarget bool) string {
	t.Helper()
	var path = t.TempDir()
	var firstCfs = []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "old_data"}.WithDefaults(),
	}
	if extraTarget {
		firstCfs = append(firstCfs, ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults())
	}
	var db = mustOpen(t, migTestOptions(path, firstCfs, nil))
	seedCF(t, db, 1, 20, OPERATION_PUT)
	if extraTarget {
		seedCF(t, db, 2, 5, OPERATION_PUT)
	}
	db.Close()
	var second = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "new_data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "old_data", TargetName: "new_data", ComparatorType: 0},
	})
	return reopenWithHook(t, path, second, hook)
}

func runSameNameMigration(t *testing.T, hook func(step string) error) string {
	t.Helper()
	var path = t.TempDir()
	var first = migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data"}.WithDefaults(),
	}, nil)
	var db = mustOpen(t, first)
	seedCF(t, db, 1, 20, OPERATION_PUT)
	db.Close()
	return reopenWithHook(t, path, migSameNameReopenOptions(path), hook)
}

func reopenWithHook(t *testing.T, path string, opts DatabaseOptions, hook func(step string) error) string {
	t.Helper()
	testMigrationHook = hook
	t.Cleanup(func() { testMigrationHook = nil })
	if hook != nil {
		if _, err := NewRocksDB(t.Context(), opts); err == nil {
			t.Fatal("open with failing migration hook: expected error, got nil")
		}
		testMigrationHook = nil
		return path
	}
	var migrated = mustOpen(t, opts)
	defer migrated.Close()
	assertCFContents(t, migrated, 1, 20, "migrated data")
	return path
}

func mustOpen(t *testing.T, opts DatabaseOptions) *DB {
	t.Helper()
	var db *DB
	var err error
	if db, err = NewRocksDB(t.Context(), opts); err != nil {
		t.Fatalf("open db: %v", err)
	}
	return db
}

func seedCF(t *testing.T, db *DB, cf uint8, n int, operation Operation) {
	t.Helper()
	var opts = make([]WriteBatchOptions, 0, n)
	for i := 1; i <= n; i++ {
		opts = append(opts, WriteBatchOptions{
			Key:       leKey(uint64(i)),
			Value:     leValue(uint64(i)),
			CF:        cf,
			Operation: operation,
		})
	}
	if err := db.WriteBatch(0, opts); err != nil {
		t.Fatalf("seed cf %d: %v", cf, err)
	}
}

func assertCFContents(t *testing.T, db *DB, cf uint8, n int, label string) {
	t.Helper()
	var keys, values = readAllKV(t, db, &ReadAllOptions{CF: cf, Reader: 0, ReturnKeys: true})
	if len(keys) != n {
		t.Fatalf("%s: got %d records, want %d", label, len(keys), n)
	}
	for i, key := range keys {
		if want := leKey(uint64(i + 1)); string(key) != string(want) {
			t.Fatalf("%s: key %d = %x, want %x", label, i, key, want)
		}
		if want := leValue(uint64(i + 1)); string(values[i]) != string(want) {
			t.Fatalf("%s: value %d = %q, want %q", label, i, values[i], want)
		}
	}
}

func migSameNameReopenOptions(path string) DatabaseOptions {
	return migTestOptions(path, []ColumnFamilyOptions{
		ColumnFamilyOptions{Name: "data", ComparatorType: COMPARATOR_U64_LE}.WithDefaults(),
	}, []LegacyColumnFamilyOptions{
		{Name: "data", TargetName: "data", ComparatorType: 0},
	})
}

func migTestOptions(path string, cfs []ColumnFamilyOptions, legacy []LegacyColumnFamilyOptions) DatabaseOptions {
	return DatabaseOptions{
		Path:              path,
		ArenaIntitialSize: 4 << 20,
		ArenaTTL:          5,
		Rocks: RocksDBOptions{
			Writers:              []WriterOptions{DefaultWriter},
			Readers:              []ReaderOptions{DefaultReader},
			ColumnFamilies:       cfs,
			LegacyColumnFamilies: legacy,
		}.WithDefaults(),
	}
}

func leKey(n uint64) []byte {
	var b = make([]byte, 8)
	binary.LittleEndian.PutUint64(b, n)
	return b
}

func leValue(n uint64) []byte {
	return fmt.Appendf(nil, "v%d", n)
}
