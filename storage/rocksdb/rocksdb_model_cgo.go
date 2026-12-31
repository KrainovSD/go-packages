//go:build cgo

package rocksdb

/*
#cgo CFLAGS: -I./connector
#include "db.h"
#include "merge_test.h"
#include <stdlib.h>
#include <string.h>

static void *concat_merge_factory(void) {
	return (void *)cf_concat_merge_create;
}
*/
import "C"
import "unsafe"

func concatMergeFactory() unsafe.Pointer {
	return unsafe.Pointer(C.concat_merge_factory())
}

func (o *RocksDBOptions) toC(arena *Arena) *C.db_opts_t {
	if o == nil {
		return nil
	}
	var cOpts = (*C.db_opts_t)(arena.alloc(unsafe.Sizeof(C.db_opts_t{}), unsafe.Alignof(C.db_opts_t{})))
	*cOpts = C.db_opts_t{
		cf_opts:      cfOptsToC(arena, o.ColumnFamilies),
		cf_count:     C.size_t(len(o.ColumnFamilies)),
		writer_opts:  writerOptsToC(arena, o.Writers),
		writer_count: C.size_t(len(o.Writers)),
		reader_opts:  readerOptsToC(arena, o.Readers),
		reader_count: C.size_t(len(o.Readers)),
		maintenance:  o.Maintenance.toC(),
		logs:         o.Logs.toC(),
		cache:        o.Cache.toC(),
		stats:        o.Stats.toC(),
	}
	return cOpts
}

func (o *MaintenanceOptions) toC() C.db_maintenance_opts_t {
	return C.db_maintenance_opts_t{
		max_background_jobs:                 optInt(o.MaxBackgroundJobs),
		max_total_wal_size:                  optU64(o.MaxTotalWalSize),
		stats_dump_period_sec:               optUnsigned(o.StatsDumpPeriodSec),
		delete_obsolete_files_period_micros: optU64(o.DeleteObsoleteFilesPeriodMicros),
		max_open_files:                      optInt(o.MaxOpenFiles),
		avoid_unnecessary_blocking_io:       optBool(o.AvoidUnnecessaryBlockingIO),
	}
}

func (o *LogsOptions) toC() C.db_logs_opts_t {
	return C.db_logs_opts_t{
		keep_log_file_num: optSize(o.KeepLogFileNum),
		max_log_file_size: optSize(o.MaxLogFileSize),
	}
}

func (o *CacheOptions) toC() C.db_cache_opts_t {
	return C.db_cache_opts_t{
		block_cache_size: optSize(o.BlockCacheSize),
	}
}

func (o *StatsOptions) toC() C.db_stats_opts_t {
	return C.db_stats_opts_t{
		statistics_level: optInt(o.StatisticsLevel),
	}
}

func (o *MutableDBOptions) toC(arena *Arena) *C.db_mutable_opts_t {
	var cOpts = (*C.db_mutable_opts_t)(arena.alloc(unsafe.Sizeof(C.db_mutable_opts_t{}), unsafe.Alignof(C.db_mutable_opts_t{})))
	*cOpts = C.db_mutable_opts_t{
		max_background_jobs:                 optInt(o.MaxBackgroundJobs),
		max_total_wal_size:                  optU64(o.MaxTotalWalSize),
		stats_dump_period_sec:               optUnsigned(o.StatsDumpPeriodSec),
		delete_obsolete_files_period_micros: optU64(o.DeleteObsoleteFilesPeriodMicros),
		max_open_files:                      optInt(o.MaxOpenFiles),
	}
	return cOpts
}

func (o *ColumnFamilyOptions) toC(arena *Arena) *C.cf_opts_t {
	var cOpts = (*C.cf_opts_t)(arena.alloc(unsafe.Sizeof(C.cf_opts_t{}), unsafe.Alignof(C.cf_opts_t{})))
	*cOpts = C.cf_opts_t{
		name:            arena.cString(o.Name),
		prefix_len:      C.size_t(o.PrefixLen),
		prefix_offset:   C.size_t(o.PrefixOffset),
		comparator_type: C.uint8_t(o.ComparatorType),
		merge_factory:   o.MergeFactory,
		memtable:        o.Memtable.toC(),
		compaction:      o.Compaction.toC(),
		compression:     o.Compression.toC(arena),
		table:           o.Table.toC(arena),
		ttl:             optU64(o.TTL),
	}
	return cOpts
}

func (o *MemtableOptions) toC() C.cf_memtable_opts_t {
	return C.cf_memtable_opts_t{
		write_buffer_size:                optSize(o.WriteBufferSize),
		max_write_buffer_number:          optInt(o.MaxWriteBufferNumber),
		min_write_buffer_number_to_merge: optInt(o.MinWriteBufferNumberToMerge),
	}
}

func (o *CompactionOptions) toC() C.cf_compaction_opts_t {
	return C.cf_compaction_opts_t{
		compaction_type:                      optInt(o.CompactionType),
		memtable_memory_budget:               optU64(o.MemtableMemoryBudget),
		level_compaction_dynamic_level_bytes: optBool(o.LevelCompactionDynamicLevelBytes),
		target_file_size_base:                optU64(o.TargetFileSizeBase),
		target_file_size_multiplier:          optInt(o.TargetFileSizeMultiplier),
		max_bytes_for_level_base:             optU64(o.MaxBytesForLevelBase),
		max_bytes_for_level_multiplier:       optDouble(o.MaxBytesForLevelMultiplier),
		level0_file_num_compaction_trigger:   optInt(o.Level0FileNumCompactionTrigger),
		level0_slowdown_writes_trigger:       optInt(o.Level0SlowdownWritesTrigger),
		level0_stop_writes_trigger:           optInt(o.Level0StopWritesTrigger),
	}
}

func (s CompressionSettings) toC(arena *Arena) C.cf_compression_opts_t {
	var levels, levelsSize = compressionLevelsToC(arena, s.PerLevel)
	var bottommost *C.bottommost_compression_opts_t
	if s.Bottommost != nil {
		bottommost = s.Bottommost.toC(arena)
	}
	return C.cf_compression_opts_t{
		compression_type: optInt(s.Type),
		per_level:        levels,
		per_level_size:   levelsSize,
		opts:             s.Opts.toC(arena),
		bottommost:       bottommost,
	}
}

func (o *CompressionOptions) toC(arena *Arena) *C.compression_opts_t {
	if o == nil {
		return nil
	}
	var cOpts = (*C.compression_opts_t)(arena.alloc(unsafe.Sizeof(C.compression_opts_t{}), unsafe.Alignof(C.compression_opts_t{})))
	*cOpts = C.compression_opts_t{
		window_bits:           optInt(o.WindowBits),
		level:                 optInt(o.Level),
		strategy:              optInt(o.Strategy),
		max_dict_bytes:        optInt(o.MaxDictBytes),
		zstd_max_train_bytes:  optInt(o.ZstdMaxTrainBytes),
		use_zstd_dict_trainer: optBool(o.UseZstdDictTrainer),
		max_dict_buffer_bytes: optU64(o.MaxDictBufferBytes),
		parallel_threads:      optInt(o.ParallelThreads),
	}
	return cOpts
}

func (o *BottommostCompressionSettings) toC(arena *Arena) *C.bottommost_compression_opts_t {
	var cOpts = (*C.bottommost_compression_opts_t)(arena.alloc(unsafe.Sizeof(C.bottommost_compression_opts_t{}), unsafe.Alignof(C.bottommost_compression_opts_t{})))
	cOpts.compression_type = optInt(o.Type)
	cOpts.opts = o.Opts.toC(arena)
	cOpts.force = optBool(o.Enabled)
	return cOpts
}

func (o *TableOptions) toC(arena *Arena) *C.cf_table_opts_t {
	if o == nil {
		return nil
	}
	var cOpts = (*C.cf_table_opts_t)(arena.alloc(unsafe.Sizeof(C.cf_table_opts_t{}), unsafe.Alignof(C.cf_table_opts_t{})))
	*cOpts = C.cf_table_opts_t{
		bloom_bits_per_key:        optDouble(o.BloomBitsPerKey),
		bloom_whole_key_filtering: optBool(o.BloomWholeKeyFiltering),
		block_cache_size:          optSize(o.BlockCacheSize),
		block_size:                optSize(o.BlockSize),
	}
	return cOpts
}

func (o *MutableCFOptions) toC(arena *Arena) *C.cf_mutable_opts_t {
	var cOpts = (*C.cf_mutable_opts_t)(arena.alloc(unsafe.Sizeof(C.cf_mutable_opts_t{}), unsafe.Alignof(C.cf_mutable_opts_t{})))
	*cOpts = C.cf_mutable_opts_t{
		memtable:    o.Memtable.toC(),
		compaction:  o.Compaction.toC(),
		compression: o.Compression.toC(arena),
		ttl:         optU64(o.TTL),
	}
	return cOpts
}

func (o *MutableMemtableOptions) toC() C.cf_mutable_memtable_opts_t {
	return C.cf_mutable_memtable_opts_t{
		write_buffer_size:       optSize(o.WriteBufferSize),
		max_write_buffer_number: optInt(o.MaxWriteBufferNumber),
	}
}

func (o *MutableCompactionOptions) toC() C.cf_mutable_compaction_opts_t {
	return C.cf_mutable_compaction_opts_t{
		target_file_size_base:              optU64(o.TargetFileSizeBase),
		target_file_size_multiplier:        optInt(o.TargetFileSizeMultiplier),
		max_bytes_for_level_base:           optU64(o.MaxBytesForLevelBase),
		max_bytes_for_level_multiplier:     optDouble(o.MaxBytesForLevelMultiplier),
		level0_file_num_compaction_trigger: optInt(o.Level0FileNumCompactionTrigger),
		level0_slowdown_writes_trigger:     optInt(o.Level0SlowdownWritesTrigger),
		level0_stop_writes_trigger:         optInt(o.Level0StopWritesTrigger),
	}
}

func (o *WriterOptions) toC(arena *Arena) *C.db_write_opts_t {
	var cOpts = (*C.db_write_opts_t)(arena.alloc(unsafe.Sizeof(C.db_write_opts_t{}), unsafe.Alignof(C.db_write_opts_t{})))
	*cOpts = C.db_write_opts_t{
		sync:                           optBool(o.Sync),
		disable_wal:                    optBool(o.DisableWal),
		no_slowdown:                    optBool(o.NoSlowdown),
		low_pri:                        optBool(o.LowPri),
		ignore_missing_column_families: optBool(o.IgnoreMissingColumnFamilies),
		memtable_insert_hint_per_batch: optBool(o.MemtableInsertHintPerBatch),
		rate_limiter_priority:          optInt(o.RateLimiterPriority),
		protection_bytes_per_key:       optSize(o.ProtectionBytesPerKey),
	}
	return cOpts
}

func (o *ReaderOptions) toC(arena *Arena) *C.db_read_opts_t {
	var cOpts = (*C.db_read_opts_t)(arena.alloc(unsafe.Sizeof(C.db_read_opts_t{}), unsafe.Alignof(C.db_read_opts_t{})))
	*cOpts = C.db_read_opts_t{
		fill_cache:                           optBool(o.FillCache),
		verify_checksums:                     optBool(o.VerifyChecksums),
		total_order_seek:                     optBool(o.TotalOrderSeek),
		prefix_same_as_start:                 optBool(o.PrefixSameAsStart),
		tailing:                              optBool(o.Tailing),
		pin_data:                             optBool(o.PinData),
		auto_prefix_mode:                     optBool(o.AutoPrefixMode),
		ignore_range_deletions:               optBool(o.IgnoreRangeDeletions),
		async_io:                             optBool(o.AsyncIO),
		optimize_multiget_for_io:             optBool(o.OptimizeMultiGetForIO),
		adaptive_readahead:                   optBool(o.AdaptiveReadahead),
		auto_readahead_size:                  optBool(o.AutoReadaheadSize),
		allow_unprepared_value:               optBool(o.AllowUnpreparedValue),
		auto_refresh_iterator_with_snapshot:  optBool(o.AutoRefreshIteratorWithSnapshot),
		background_purge_on_iterator_cleanup: optBool(o.BackgroundPurgeOnIteratorCleanup),
		deadline:                             optU64(o.Deadline),
		io_timeout:                           optU64(o.IOTimeout),
		read_tier:                            optInt(o.ReadTier),
		rate_limiter_priority:                optInt(o.RateLimiterPriority),
		value_size_soft_limit:                optU64(o.ValueSizeSoftLimit),
		max_skippable_internal_keys:          optU64(o.MaxSkippableInternalKeys),
		readahead_size:                       optSize(o.ReadaheadSize),
		merge_operand_count_threshold:        optSize(o.MergeOperandCountThreshold),
	}
	return cOpts
}

func (o *FlushOptions) toC(arena *Arena) *C.db_flush_opts_t {
	var cOpts = (*C.db_flush_opts_t)(arena.alloc(unsafe.Sizeof(C.db_flush_opts_t{}), unsafe.Alignof(C.db_flush_opts_t{})))
	*cOpts = C.db_flush_opts_t{
		wait:              optBool(o.Wait),
		allow_write_stall: optBool(o.AllowWriteStall),
	}
	return cOpts
}

func cfOptsToC(arena *Arena, cfs []ColumnFamilyOptions) **C.cf_opts_t {
	if len(cfs) == 0 {
		return nil
	}
	var ptr = (**C.cf_opts_t)(arena.alloc(
		uintptr(len(cfs))*unsafe.Sizeof((*C.cf_opts_t)(nil)),
		unsafe.Alignof((*C.cf_opts_t)(nil)),
	))
	var items = unsafe.Slice(ptr, len(cfs))
	for i := range cfs {
		items[i] = cfs[i].toC(arena)
	}
	return ptr
}

func writerOptsToC(arena *Arena, writers []WriterOptions) **C.db_write_opts_t {
	if len(writers) == 0 {
		return nil
	}
	var ptr = (**C.db_write_opts_t)(arena.alloc(
		uintptr(len(writers))*unsafe.Sizeof((*C.db_write_opts_t)(nil)),
		unsafe.Alignof((*C.db_write_opts_t)(nil)),
	))
	var items = unsafe.Slice(ptr, len(writers))
	for i := range writers {
		items[i] = writers[i].toC(arena)
	}
	return ptr
}

func readerOptsToC(arena *Arena, readers []ReaderOptions) **C.db_read_opts_t {
	if len(readers) == 0 {
		return nil
	}
	var ptr = (**C.db_read_opts_t)(arena.alloc(
		uintptr(len(readers))*unsafe.Sizeof((*C.db_read_opts_t)(nil)),
		unsafe.Alignof((*C.db_read_opts_t)(nil)),
	))
	var items = unsafe.Slice(ptr, len(readers))
	for i := range readers {
		items[i] = readers[i].toC(arena)
	}
	return ptr
}

func compressionLevelsToC(arena *Arena, levels []Compression) (*C.int, C.size_t) {
	if len(levels) == 0 {
		return nil, 0
	}
	var ptr = (*C.int)(arena.alloc(
		uintptr(len(levels))*unsafe.Sizeof(C.int(0)),
		unsafe.Alignof(C.int(0)),
	))
	var items = unsafe.Slice(ptr, len(levels))
	for i, level := range levels {
		items[i] = C.int(level)
	}
	return ptr, C.size_t(len(levels))
}

func optInt[T ~int](v *T) C.opt_int_t {
	if v == nil {
		return C.opt_int_t{}
	}
	return C.opt_int_t{has: true, v: C.int(*v)}
}

func optSize(v *uint64) C.opt_size_t {
	if v == nil {
		return C.opt_size_t{}
	}
	return C.opt_size_t{has: true, v: C.size_t(*v)}
}

func optU64(v *uint64) C.opt_u64_t {
	if v == nil {
		return C.opt_u64_t{}
	}
	return C.opt_u64_t{has: true, v: C.uint64_t(*v)}
}

func optBool(v *bool) C.opt_bool_t {
	if v == nil {
		return C.opt_bool_t{}
	}
	return C.opt_bool_t{has: true, v: C.bool(*v)}
}

func optUnsigned(v *uint32) C.opt_unsigned_t {
	if v == nil {
		return C.opt_unsigned_t{}
	}
	return C.opt_unsigned_t{has: true, v: C.uint(*v)}
}

func optDouble(v *float64) C.opt_double_t {
	if v == nil {
		return C.opt_double_t{}
	}
	return C.opt_double_t{has: true, v: C.double(*v)}
}
