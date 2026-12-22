// Copyright 2026 KrainovSD
#ifndef STORAGE_ROCKSDB_CONNECTOR_CF_H_
#define STORAGE_ROCKSDB_CONNECTOR_CF_H_
#include "helpers.h"
#include "rocksdb_vendor/c.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct {
    opt_double_t bloom_bits_per_key;
    opt_bool_t bloom_whole_key_filtering;
    opt_size_t block_cache_size;
    opt_size_t block_size;
} cf_table_opts_t;

typedef struct {
    opt_int_t window_bits;
    opt_int_t level;
    opt_int_t strategy;
    opt_int_t max_dict_bytes;
    opt_int_t zstd_max_train_bytes;
    opt_bool_t use_zstd_dict_trainer;
    opt_u64_t max_dict_buffer_bytes;
    opt_int_t parallel_threads;
} compression_opts_t;

typedef struct {
    opt_int_t compression_type;
    compression_opts_t *opts;
    opt_bool_t force;
} bottommost_compression_opts_t;

typedef struct {
    opt_int_t compression_type;
    const int *per_level;
    size_t per_level_size;
    compression_opts_t *opts;
    bottommost_compression_opts_t *bottommost;
} cf_compression_opts_t;

typedef struct {
    opt_size_t write_buffer_size;
    opt_int_t max_write_buffer_number;
    opt_int_t min_write_buffer_number_to_merge;
} cf_memtable_opts_t;

typedef struct {
    opt_int_t compaction_type;
    opt_u64_t memtable_memory_budget;
    opt_bool_t level_compaction_dynamic_level_bytes;
    opt_u64_t target_file_size_base;
    opt_int_t target_file_size_multiplier;
    opt_u64_t max_bytes_for_level_base;
    opt_double_t max_bytes_for_level_multiplier;
    opt_int_t level0_file_num_compaction_trigger;
    opt_int_t level0_slowdown_writes_trigger;
    opt_int_t level0_stop_writes_trigger;
} cf_compaction_opts_t;

typedef struct {
    const char *name;

    size_t prefix_len;
    size_t prefix_offset;
    uint8_t comparator_type;
    rocksdb_mergeoperator_t *merge_operator;

    cf_memtable_opts_t memtable;
    cf_compaction_opts_t compaction;
    cf_compression_opts_t compression;
    cf_table_opts_t *table;
    opt_u64_t ttl;
} cf_opts_t;

typedef struct {
    opt_size_t write_buffer_size;
    opt_int_t max_write_buffer_number;
} cf_mutable_memtable_opts_t;

typedef struct {
    opt_u64_t target_file_size_base;
    opt_int_t target_file_size_multiplier;
    opt_u64_t max_bytes_for_level_base;
    opt_double_t max_bytes_for_level_multiplier;
    opt_int_t level0_file_num_compaction_trigger;
    opt_int_t level0_slowdown_writes_trigger;
    opt_int_t level0_stop_writes_trigger;
} cf_mutable_compaction_opts_t;

typedef struct {
    cf_mutable_memtable_opts_t memtable;
    cf_mutable_compaction_opts_t compaction;
    cf_compression_opts_t compression;
    opt_u64_t ttl;
} cf_mutable_opts_t;

enum cf_comparator_type { CF_COMPARATOR_U64_LE = 1 };

rocksdb_options_t *cf_create(cf_opts_t *cfg, rocksdb_cache_t *shared_cache);

void cf_set_options(rocksdb_t *db, rocksdb_column_family_handle_t *handle,
                    cf_mutable_opts_t *cfg, char **err);

#endif // STORAGE_ROCKSDB_CONNECTOR_CF_H_
