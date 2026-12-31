package rocksdb

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

type ComparatorType uint8

const (
	COMPARATOR_U64_LE ComparatorType = iota + 1
)

type ReadTier int

const (
	READ_TIER_READ_ALL    ReadTier = 0
	READ_TIER_BLOCK_CACHE ReadTier = 1
)

type RateLimiterPriority int

const (
	RATE_LIMITER_IO_LOW   RateLimiterPriority = 0
	RATE_LIMITER_IO_MID   RateLimiterPriority = 1
	RATE_LIMITER_IO_HIGH  RateLimiterPriority = 2
	RATE_LIMITER_IO_USER  RateLimiterPriority = 3
	RATE_LIMITER_IO_TOTAL RateLimiterPriority = 4
)

type Compression int

const (
	COMPRESSION_NO Compression = iota
	COMPRESSION_SNAPPY
	COMPRESSION_ZLIB
	COMPRESSION_BZ2
	COMPRESSION_LZ4
	COMPRESSION_LZ4HC
	COMPRESSION_XPRESS
	COMPRESSION_ZSTD
)

type CompactionType int

const (
	COMPACTION_LEVEL CompactionType = iota
	COMPACTION_UNIVERSAL
	COMPACTION_FIFO
)

type StatisticsLevel int

const (
	STATISTICS_LEVEL_DISABLE_ALL             StatisticsLevel = 0
	STATISTICS_LEVEL_EXCEPT_HISTOGRAM_TIMERS StatisticsLevel = 1
	STATISTICS_LEVEL_EXCEPT_TIMERS           StatisticsLevel = 2
	STATISTICS_LEVEL_EXCEPT_DETAILED_TIMERS  StatisticsLevel = 3
	STATISTICS_LEVEL_EXCEPT_TIME_FOR_MUTEX   StatisticsLevel = 4
	STATISTICS_LEVEL_ALL                     StatisticsLevel = 5
)

const migrationCFNamePrefix = "__mig__"

type RocksDBOptions struct {
	ColumnFamilies       []ColumnFamilyOptions
	LegacyColumnFamilies []LegacyColumnFamilyOptions
	Writers              []WriterOptions
	Readers              []ReaderOptions

	Maintenance MaintenanceOptions
	Logs        LogsOptions
	Cache       CacheOptions
	Stats       StatsOptions
}

type LegacyColumnFamilyOptions struct {
	Name           string
	TargetName     string
	ComparatorType ComparatorType
	MergeFactory   unsafe.Pointer
}

type MaintenanceOptions struct {
	MaxBackgroundJobs               *int
	MaxTotalWalSize                 *uint64
	StatsDumpPeriodSec              *uint32
	DeleteObsoleteFilesPeriodMicros *uint64
	MaxOpenFiles                    *int
	AvoidUnnecessaryBlockingIO      *bool
}

type LogsOptions struct {
	KeepLogFileNum *uint64
	MaxLogFileSize *uint64
}

type CacheOptions struct {
	BlockCacheSize *uint64
}

type StatsOptions struct {
	StatisticsLevel *StatisticsLevel
}

type FlushOptions struct {
	Wait            *bool
	AllowWriteStall *bool
}

type ColumnFamilyOptions struct {
	Name           string
	PrefixLen      uint64
	PrefixOffset   uint64
	ComparatorType ComparatorType
	MergeFactory   unsafe.Pointer

	Memtable    MemtableOptions
	Compaction  CompactionOptions
	Compression CompressionSettings
	Table       *TableOptions
	TTL         *uint64
}

type MemtableOptions struct {
	WriteBufferSize             *uint64
	MaxWriteBufferNumber        *int
	MinWriteBufferNumberToMerge *int
}

type CompactionOptions struct {
	CompactionType                   *CompactionType
	MemtableMemoryBudget             *uint64
	LevelCompactionDynamicLevelBytes *bool
	TargetFileSizeBase               *uint64
	TargetFileSizeMultiplier         *int
	MaxBytesForLevelBase             *uint64
	MaxBytesForLevelMultiplier       *float64
	Level0FileNumCompactionTrigger   *int
	Level0SlowdownWritesTrigger      *int
	Level0StopWritesTrigger          *int
}

type CompressionSettings struct {
	Type       *Compression
	PerLevel   []Compression
	Opts       *CompressionOptions
	Bottommost *BottommostCompressionSettings
}

func (s CompressionSettings) isEmpty() bool {
	return s.Type == nil && len(s.PerLevel) == 0 && s.Opts == nil && s.Bottommost == nil
}

type BottommostCompressionSettings struct {
	Type    *Compression
	Enabled *bool
	Opts    *CompressionOptions
}

type CompressionOptions struct {
	WindowBits         *int
	Level              *int
	Strategy           *int
	MaxDictBytes       *int
	ZstdMaxTrainBytes  *int
	UseZstdDictTrainer *bool
	MaxDictBufferBytes *uint64
	ParallelThreads    *int
}

type TableOptions struct {
	BloomBitsPerKey        *float64
	BloomWholeKeyFiltering *bool
	BlockCacheSize         *uint64
	BlockSize              *uint64
}

type MutableDBOptions struct {
	MaxBackgroundJobs               *int
	MaxTotalWalSize                 *uint64
	StatsDumpPeriodSec              *uint32
	DeleteObsoleteFilesPeriodMicros *uint64
	MaxOpenFiles                    *int
}

type MutableCFOptions struct {
	Memtable    MutableMemtableOptions
	Compaction  MutableCompactionOptions
	Compression CompressionSettings
	TTL         *uint64
}

type MutableMemtableOptions struct {
	WriteBufferSize      *uint64
	MaxWriteBufferNumber *int
}

type MutableCompactionOptions struct {
	TargetFileSizeBase             *uint64
	TargetFileSizeMultiplier       *int
	MaxBytesForLevelBase           *uint64
	MaxBytesForLevelMultiplier     *float64
	Level0FileNumCompactionTrigger *int
	Level0SlowdownWritesTrigger    *int
	Level0StopWritesTrigger        *int
}

type WriterOptions struct {
	Sync                        *bool
	DisableWal                  *bool
	NoSlowdown                  *bool
	LowPri                      *bool
	IgnoreMissingColumnFamilies *bool
	MemtableInsertHintPerBatch  *bool
	RateLimiterPriority         *RateLimiterPriority
	ProtectionBytesPerKey       *uint64
}

type ReaderOptions struct {
	FillCache                        *bool
	VerifyChecksums                  *bool
	TotalOrderSeek                   *bool
	PrefixSameAsStart                *bool
	Tailing                          *bool
	PinData                          *bool
	AutoPrefixMode                   *bool
	IgnoreRangeDeletions             *bool
	AsyncIO                          *bool
	OptimizeMultiGetForIO            *bool
	AdaptiveReadahead                *bool
	AutoReadaheadSize                *bool
	AllowUnpreparedValue             *bool
	AutoRefreshIteratorWithSnapshot  *bool
	BackgroundPurgeOnIteratorCleanup *bool
	Deadline                         *uint64
	IOTimeout                        *uint64
	ReadTier                         *ReadTier
	RateLimiterPriority              *RateLimiterPriority
	ValueSizeSoftLimit               *uint64
	MaxSkippableInternalKeys         *uint64
	ReadaheadSize                    *uint64
	MergeOperandCountThreshold       *uint64
}

func (opts RocksDBOptions) WithDefaults() *RocksDBOptions {
	opts.Maintenance.MaxBackgroundJobs = valueOrDefault(opts.Maintenance.MaxBackgroundJobs, runtime.NumCPU())
	opts.Maintenance.MaxTotalWalSize = valueOrDefault(opts.Maintenance.MaxTotalWalSize, uint64(64<<20))
	opts.Maintenance.AvoidUnnecessaryBlockingIO = valueOrDefault(opts.Maintenance.AvoidUnnecessaryBlockingIO, true)
	opts.Maintenance.DeleteObsoleteFilesPeriodMicros = valueOrDefault(opts.Maintenance.DeleteObsoleteFilesPeriodMicros, uint64(6*60*60*1_000_000))
	opts.Maintenance.MaxOpenFiles = valueOrDefault(opts.Maintenance.MaxOpenFiles, 1024)
	opts.Logs.KeepLogFileNum = valueOrDefault(opts.Logs.KeepLogFileNum, uint64(3))
	opts.Logs.MaxLogFileSize = valueOrDefault(opts.Logs.MaxLogFileSize, uint64(5<<20))
	opts.Stats.StatisticsLevel = valueOrDefault(opts.Stats.StatisticsLevel, STATISTICS_LEVEL_EXCEPT_DETAILED_TIMERS)
	if len(opts.ColumnFamilies) > 0 {
		opts.Cache.BlockCacheSize = valueOrDefault(opts.Cache.BlockCacheSize, uint64((len(opts.ColumnFamilies)*8)<<20))
	}
	return &opts
}

func (opts ColumnFamilyOptions) WithDefaults() ColumnFamilyOptions {
	if opts.Compression.isEmpty() {
		opts.Compression.PerLevel = []Compression{COMPRESSION_NO, COMPRESSION_LZ4, COMPRESSION_ZSTD}
	}
	opts.Memtable.WriteBufferSize = valueOrDefault(opts.Memtable.WriteBufferSize, uint64(4<<20))
	opts.Memtable.MinWriteBufferNumberToMerge = valueOrDefault(opts.Memtable.MinWriteBufferNumberToMerge, 2)
	opts.Memtable.MaxWriteBufferNumber = valueOrDefault(opts.Memtable.MaxWriteBufferNumber, 4)
	opts.Compaction.TargetFileSizeBase = valueOrDefault(opts.Compaction.TargetFileSizeBase, uint64(8<<20))
	opts.Compaction.TargetFileSizeMultiplier = valueOrDefault(opts.Compaction.TargetFileSizeMultiplier, 1)
	opts.Compaction.MaxBytesForLevelBase = valueOrDefault(opts.Compaction.MaxBytesForLevelBase, uint64(64<<20))
	opts.Compaction.MaxBytesForLevelMultiplier = valueOrDefault(opts.Compaction.MaxBytesForLevelMultiplier, 10.0)
	opts.Compaction.LevelCompactionDynamicLevelBytes = valueOrDefault(opts.Compaction.LevelCompactionDynamicLevelBytes, true)
	opts.Compaction.Level0FileNumCompactionTrigger = valueOrDefault(opts.Compaction.Level0FileNumCompactionTrigger, 4)
	opts.Compaction.Level0SlowdownWritesTrigger = valueOrDefault(opts.Compaction.Level0SlowdownWritesTrigger, 20)
	opts.Compaction.Level0StopWritesTrigger = valueOrDefault(opts.Compaction.Level0StopWritesTrigger, 36)
	var table TableOptions
	if opts.Table != nil {
		table = *opts.Table
	}
	table.BloomBitsPerKey = valueOrDefault(table.BloomBitsPerKey, 10.0)
	table.BloomWholeKeyFiltering = valueOrDefault(table.BloomWholeKeyFiltering, true)
	opts.Table = &table
	return opts
}

var DefaultReader = ReaderOptions{
	FillCache:       new(true),
	VerifyChecksums: new(true),
}

var DefaultPrefixReader = ReaderOptions{
	FillCache:         new(true),
	VerifyChecksums:   new(true),
	PrefixSameAsStart: new(true),
}

var DefaultWriter = WriterOptions{
	Sync: new(true),
}

var DefaultNoSyncWriter = WriterOptions{
	Sync: new(false),
}

type Operation uint8

const (
	OPERATION_PUT Operation = iota + 1
	OPERATION_MERGE
	OPERATION_DELETE
)

func valueOrDefault[T any](v *T, def T) *T {
	if v != nil {
		return v
	}
	return new(def)
}

var ErrCgoRequired = errors.New("rocksdb: cgo is required")

var ErrDBClosed = errors.New("rocksdb: db is closed")

var ErrMetricsDisabled = errors.New("rocksdb: metrics is disabled")

var ErrIteratorClosed = errors.New("rocksdb: iterator is closed")

type DatabaseOptions struct {
	Path                  string
	MaxWorkers            uint64
	ArenaPoolMinSize      uint64
	ArenaPoolMaxSize      uint64
	ArenaPoolScanDuration time.Duration
	ArenaIntitialSize     uint64
	ArenaTTL              uint8
	Rocks                 *RocksDBOptions
}

func (o *DatabaseOptions) validate() error {
	if o.Path == "" {
		return errors.New("path can't be empty")
	}
	if o.Rocks != nil {
		if err := validateLegacyColumnFamilies(o.Rocks); err != nil {
			return err
		}
	}
	return nil
}

func validateLegacyColumnFamilies(rocks *RocksDBOptions) error {
	var legacy = rocks.LegacyColumnFamilies
	if len(legacy) == 0 {
		return nil
	}
	var targets = make(map[string]int, len(rocks.ColumnFamilies))
	for i := range rocks.ColumnFamilies {
		targets[rocks.ColumnFamilies[i].Name] = i
		if strings.HasPrefix(rocks.ColumnFamilies[i].Name, migrationCFNamePrefix) {
			return fmt.Errorf("legacy cf: column family name %q uses reserved prefix %q",
				rocks.ColumnFamilies[i].Name, migrationCFNamePrefix)
		}
	}
	var oldNames = make(map[string]struct{}, len(legacy))
	var targetNames = make(map[string]struct{}, len(legacy))
	for i, l := range legacy {
		if l.Name == "" {
			return fmt.Errorf("legacy cf #%d: old name can't be empty", i)
		}
		if l.Name == "default" {
			return fmt.Errorf("legacy cf #%d: old name can't be %q", i, "default")
		}
		if strings.HasPrefix(l.Name, migrationCFNamePrefix) {
			return fmt.Errorf("legacy cf %q: old name can't use reserved prefix %q",
				l.Name, migrationCFNamePrefix)
		}
		if l.TargetName == "" {
			return fmt.Errorf("legacy cf %q: target name can't be empty", l.Name)
		}
		if _, ok := targets[l.TargetName]; !ok {
			return fmt.Errorf("legacy cf %q: target %q is not present in ColumnFamilies",
				l.Name, l.TargetName)
		}
		if _, dup := oldNames[l.Name]; dup {
			return fmt.Errorf("legacy cf %q: duplicate old name", l.Name)
		}
		if _, dup := targetNames[l.TargetName]; dup {
			return fmt.Errorf("legacy cf %q: duplicate target %q",
				l.Name, l.TargetName)
		}
		oldNames[l.Name] = struct{}{}
		targetNames[l.TargetName] = struct{}{}
	}
	for _, l := range legacy {
		if l.Name == l.TargetName {
			continue
		}
		if _, clash := targets[l.Name]; clash {
			return fmt.Errorf("legacy cf %q: old name collides with column family %q from ColumnFamilies",
				l.Name, l.Name)
		}
	}
	return nil
}

type ReadOptions struct {
	CF       uint8
	Key      []byte
	Reader   uint8
	Snapshot *Snapshot
}

type ReadAllOptions struct {
	Prefix     []byte
	PrefixLen  uint64
	CF         uint8
	Reader     uint8
	Limit      uint64
	Offset     uint64
	Cursor     []byte
	Reverse    bool
	ReturnKeys bool
	Snapshot   *Snapshot
}

type IteratorOptions struct {
	CF       uint8
	Reader   uint8
	Snapshot *Snapshot
}

type ReadBatchSingleOptions struct {
	Keys       [][]byte
	Cf         uint8
	Reader     uint8
	SortedKeys bool
	Snapshot   *Snapshot
}

type ReadBatchMultipleOptions struct {
	Keys     [][]byte
	CFs      []uint8
	Reader   uint8
	Snapshot *Snapshot
}

type WriteOptions struct {
	CF        uint8
	Key       []byte
	Value     []byte
	Writer    uint8
	Operation Operation
}

type WriteBatchOptions struct {
	Key       []byte
	Value     []byte
	CF        uint8
	Reader    *uint8
	Operation Operation
}

type Dump struct {
	CF     uint8
	Values [][]byte
	Keys   [][]byte
}

type Stats struct {
	DB             DBStats
	Memory         MemoryUsage
	ColumnFamilies []CFStats
}

type MemoryUsage struct {
	MemTableTotal     uint64
	MemTableUnflushed uint64
	TableReaders      uint64
	CacheTotal        uint64
}

type DBStats struct {
	BackgroundErrors          uint64
	NumRunningCompactions     uint64
	NumRunningFlushes         uint64
	NumUnscheduledCompactions uint64
	IsWriteStopped            bool
	NumSnapshots              uint64
	OldestSnapshotTime        uint64
}

type CFStats struct {
	EstimateNumKeys                uint64
	NumEntriesActiveMemTable       uint64
	NumEntriesImmMemTables         uint64
	NumDeletesActiveMemTable       uint64
	NumDeletesImmMemTables         uint64
	CurSizeActiveMemTable          uint64
	CurSizeAllMemTables            uint64
	SizeAllMemTables               uint64
	NumImmutableMemTable           uint64
	MemTableFlushPending           bool
	CompactionPending              bool
	TotalSSTFilesSize              uint64
	LiveSSTFilesSize               uint64
	ObsoleteSSTFilesSize           uint64
	NumFilesAtLevel                [7]uint64
	EstimateTableReadersMem        uint64
	EstimatePendingCompactionBytes uint64
	EstimateLiveDataSize           uint64
	BaseLevel                      uint64
	BlockCacheUsage                uint64
	BlockCachePinnedUsage          uint64
	BlockCacheCapacity             uint64
	NumLiveVersions                uint64
}

type Metrics struct {
	Tickers    [TICKERS_COUNT]uint64
	Histograms [HISTOGRAMS_COUNT]HistogramData
}

type HistogramData struct {
	Count   uint64
	Sum     uint64
	Min     float64
	Max     float64
	Median  float64
	P95     float64
	P99     float64
	Average float64
	StdDev  float64
}

const (
	TICKERS_COUNT    = 267
	HISTOGRAMS_COUNT = 80
)

type TickerID uint32

type HistogramID uint32

const (
	TICKER_BLOCK_CACHE_MISS                  TickerID = 0
	TICKER_BLOCK_CACHE_HIT                   TickerID = 1
	TICKER_BLOCK_CACHE_ADD                   TickerID = 2
	TICKER_BLOCK_CACHE_INDEX_MISS            TickerID = 4
	TICKER_BLOCK_CACHE_INDEX_HIT             TickerID = 5
	TICKER_BLOCK_CACHE_FILTER_MISS           TickerID = 8
	TICKER_BLOCK_CACHE_FILTER_HIT            TickerID = 9
	TICKER_BLOCK_CACHE_DATA_MISS             TickerID = 12
	TICKER_BLOCK_CACHE_DATA_HIT              TickerID = 13
	TICKER_BLOCK_CACHE_BYTES_READ            TickerID = 16
	TICKER_BLOCK_CACHE_BYTES_WRITE           TickerID = 17
	TICKER_BLOOM_FILTER_USEFUL               TickerID = 35
	TICKER_BLOOM_FILTER_FULL_POSITIVE        TickerID = 36
	TICKER_BLOOM_FILTER_FULL_TRUE_POSITIVE   TickerID = 37
	TICKER_BLOOM_FILTER_PREFIX_CHECKED       TickerID = 38
	TICKER_BLOOM_FILTER_PREFIX_USEFUL        TickerID = 39
	TICKER_BLOOM_FILTER_PREFIX_TRUE_POSITIVE TickerID = 40
	TICKER_MEMTABLE_HIT                      TickerID = 45
	TICKER_MEMTABLE_MISS                     TickerID = 46
	TICKER_GET_HIT_L0                        TickerID = 47
	TICKER_GET_HIT_L1                        TickerID = 48
	TICKER_GET_HIT_L2_AND_UP                 TickerID = 49
	TICKER_NUMBER_KEYS_WRITTEN               TickerID = 58
	TICKER_NUMBER_KEYS_READ                  TickerID = 59
	TICKER_NUMBER_KEYS_UPDATED               TickerID = 60
	TICKER_BYTES_WRITTEN                     TickerID = 61
	TICKER_BYTES_READ                        TickerID = 62
	TICKER_NUMBER_DB_SEEK                    TickerID = 63
	TICKER_NUMBER_DB_NEXT                    TickerID = 64
	TICKER_NUMBER_DB_PREV                    TickerID = 65
	TICKER_ITER_BYTES_READ                   TickerID = 69
	TICKER_NUMBER_OF_RESEEKS_IN_ITERATION    TickerID = 71
	TICKER_STALL_MICROS                      TickerID = 76
	TICKER_NUMBER_MULTIGET_CALLS             TickerID = 78
	TICKER_NUMBER_MULTIGET_KEYS_READ         TickerID = 79
	TICKER_NUMBER_MULTIGET_BYTES_READ        TickerID = 80
	TICKER_NUMBER_MULTIGET_KEYS_FOUND        TickerID = 81
	TICKER_WAL_FILE_SYNCED                   TickerID = 84
	TICKER_WAL_FILE_BYTES                    TickerID = 85
	TICKER_WRITE_DONE_BY_SELF                TickerID = 91
	TICKER_WRITE_DONE_BY_OTHER               TickerID = 92
	TICKER_WRITE_WITH_WAL                    TickerID = 93
	TICKER_COMPACT_READ_BYTES                TickerID = 94
	TICKER_COMPACT_WRITE_BYTES               TickerID = 95
	TICKER_FLUSH_WRITE_BYTES                 TickerID = 96
	TICKER_NUMBER_BLOCK_COMPRESSED           TickerID = 107
	TICKER_NUMBER_BLOCK_DECOMPRESSED         TickerID = 108
	TICKER_BYTES_COMPRESSED_FROM             TickerID = 109
	TICKER_BYTES_COMPRESSED_TO               TickerID = 110
	TICKER_BYTES_COMPRESSION_BYPASSED        TickerID = 111
	TICKER_BYTES_COMPRESSION_REJECTED        TickerID = 112
	TICKER_ERROR_HANDLER_BG_ERROR_COUNT      TickerID = 177
	TICKER_MEMTABLE_PAYLOAD_BYTES_AT_FLUSH   TickerID = 183
	TICKER_MEMTABLE_GARBAGE_BYTES_AT_FLUSH   TickerID = 184
)

const (
	HISTOGRAM_DB_GET                       HistogramID = 0
	HISTOGRAM_DB_WRITE                     HistogramID = 1
	HISTOGRAM_COMPACTION_TIME              HistogramID = 2
	HISTOGRAM_WAL_FILE_SYNC_MICROS         HistogramID = 7
	HISTOGRAM_TABLE_OPEN_IO_MICROS         HistogramID = 9
	HISTOGRAM_DB_MULTIGET                  HistogramID = 10
	HISTOGRAM_READ_BLOCK_COMPACTION_MICROS HistogramID = 11
	HISTOGRAM_READ_BLOCK_GET_MICROS        HistogramID = 12
	HISTOGRAM_WRITE_STALL                  HistogramID = 16
	HISTOGRAM_SST_READ_MICROS              HistogramID = 17
	HISTOGRAM_BYTES_PER_READ               HistogramID = 31
	HISTOGRAM_BYTES_PER_WRITE              HistogramID = 32
	HISTOGRAM_BYTES_PER_MULTIGET           HistogramID = 33
	HISTOGRAM_FLUSH_TIME                   HistogramID = 50
)

type PerfLevel int

const (
	PERF_LEVEL_DISABLE                              PerfLevel = 1
	PERF_LEVEL_ENABLE_COUNT                         PerfLevel = 2
	PERF_LEVEL_ENABLE_WAIT                          PerfLevel = 3
	PERF_LEVEL_ENABLE_TIME_EXCEPT_FOR_MUTEX         PerfLevel = 4
	PERF_LEVEL_ENABLE_TIME_AND_CPU_EXCEPT_FOR_MUTEX PerfLevel = 5
	PERF_LEVEL_ENABLE_TIME                          PerfLevel = 6
)

const PERF_METRICS_COUNT = 84

type PerfMetrics struct {
	Values [PERF_METRICS_COUNT]uint64
}

type PerfMetricID uint32

const (
	PERF_USER_KEY_COMPARISON_COUNT         PerfMetricID = 0
	PERF_BLOCK_CACHE_HIT_COUNT             PerfMetricID = 1
	PERF_BLOCK_READ_COUNT                  PerfMetricID = 2
	PERF_BLOCK_READ_BYTE                   PerfMetricID = 3
	PERF_BLOCK_READ_TIME                   PerfMetricID = 4
	PERF_BLOCK_CHECKSUM_TIME               PerfMetricID = 5
	PERF_BLOCK_DECOMPRESS_TIME             PerfMetricID = 6
	PERF_GET_READ_BYTES                    PerfMetricID = 7
	PERF_MULTIGET_READ_BYTES               PerfMetricID = 8
	PERF_ITER_READ_BYTES                   PerfMetricID = 9
	PERF_INTERNAL_KEY_SKIPPED_COUNT        PerfMetricID = 10
	PERF_INTERNAL_DELETE_SKIPPED_COUNT     PerfMetricID = 11
	PERF_INTERNAL_RECENT_SKIPPED_COUNT     PerfMetricID = 12
	PERF_INTERNAL_MERGE_COUNT              PerfMetricID = 13
	PERF_GET_SNAPSHOT_TIME                 PerfMetricID = 14
	PERF_GET_FROM_MEMTABLE_TIME            PerfMetricID = 15
	PERF_GET_FROM_MEMTABLE_COUNT           PerfMetricID = 16
	PERF_GET_POST_PROCESS_TIME             PerfMetricID = 17
	PERF_GET_FROM_OUTPUT_FILES_TIME        PerfMetricID = 18
	PERF_SEEK_ON_MEMTABLE_TIME             PerfMetricID = 19
	PERF_SEEK_ON_MEMTABLE_COUNT            PerfMetricID = 20
	PERF_NEXT_ON_MEMTABLE_COUNT            PerfMetricID = 21
	PERF_PREV_ON_MEMTABLE_COUNT            PerfMetricID = 22
	PERF_SEEK_CHILD_SEEK_TIME              PerfMetricID = 23
	PERF_SEEK_CHILD_SEEK_COUNT             PerfMetricID = 24
	PERF_SEEK_MIN_HEAP_TIME                PerfMetricID = 25
	PERF_SEEK_MAX_HEAP_TIME                PerfMetricID = 26
	PERF_SEEK_INTERNAL_SEEK_TIME           PerfMetricID = 27
	PERF_FIND_NEXT_USER_ENTRY_TIME         PerfMetricID = 28
	PERF_WRITE_WAL_TIME                    PerfMetricID = 29
	PERF_WRITE_MEMTABLE_TIME               PerfMetricID = 30
	PERF_WRITE_DELAY_TIME                  PerfMetricID = 31
	PERF_WRITE_PRE_AND_POST_PROCESS_TIME   PerfMetricID = 32
	PERF_DB_MUTEX_LOCK_NANOS               PerfMetricID = 33
	PERF_DB_CONDITION_WAIT_NANOS           PerfMetricID = 34
	PERF_MERGE_OPERATOR_TIME_NANOS         PerfMetricID = 35
	PERF_READ_INDEX_BLOCK_NANOS            PerfMetricID = 36
	PERF_READ_FILTER_BLOCK_NANOS           PerfMetricID = 37
	PERF_NEW_TABLE_BLOCK_ITER_NANOS        PerfMetricID = 38
	PERF_NEW_TABLE_ITERATOR_NANOS          PerfMetricID = 39
	PERF_BLOCK_SEEK_NANOS                  PerfMetricID = 40
	PERF_FIND_TABLE_NANOS                  PerfMetricID = 41
	PERF_BLOOM_MEMTABLE_HIT_COUNT          PerfMetricID = 42
	PERF_BLOOM_MEMTABLE_MISS_COUNT         PerfMetricID = 43
	PERF_BLOOM_SST_HIT_COUNT               PerfMetricID = 44
	PERF_BLOOM_SST_MISS_COUNT              PerfMetricID = 45
	PERF_KEY_LOCK_WAIT_TIME                PerfMetricID = 46
	PERF_KEY_LOCK_WAIT_COUNT               PerfMetricID = 47
	PERF_NUMBER_ASYNC_SEEK                 PerfMetricID = 68
	PERF_INTERNAL_RANGE_DEL_RESEEK_COUNT   PerfMetricID = 75
	PERF_BLOCK_READ_CPU_TIME               PerfMetricID = 76
	PERF_INTERNAL_MERGE_POINT_LOOKUP_COUNT PerfMetricID = 77
	PERF_DATA_BLOCK_READ_BYTE              PerfMetricID = 78
	PERF_INDEX_BLOCK_READ_BYTE             PerfMetricID = 79
	PERF_FILTER_BLOCK_READ_BYTE            PerfMetricID = 80
	PERF_COMPRESSION_DICT_BLOCK_READ_BYTE  PerfMetricID = 81
	PERF_METADATA_BLOCK_READ_BYTE          PerfMetricID = 82
)
