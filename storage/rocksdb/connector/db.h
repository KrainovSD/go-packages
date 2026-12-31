// Copyright 2026 KrainovSD
#ifndef STORAGE_ROCKSDB_CONNECTOR_DB_H_
#define STORAGE_ROCKSDB_CONNECTOR_DB_H_
#include "cf.h"
#include "helpers.h"
#include "rocksdb_vendor/c.h"
#include <pthread.h>
#include <stddef.h>
#include <stdint.h>

typedef struct {
    opt_bool_t fill_cache;
    opt_bool_t verify_checksums;
    opt_bool_t total_order_seek;
    opt_bool_t prefix_same_as_start;
    opt_bool_t tailing;
    opt_bool_t pin_data;
    opt_bool_t auto_prefix_mode;
    opt_bool_t ignore_range_deletions;
    opt_bool_t async_io;
    opt_bool_t optimize_multiget_for_io;
    opt_bool_t adaptive_readahead;
    opt_bool_t auto_readahead_size;
    opt_bool_t allow_unprepared_value;
    opt_bool_t auto_refresh_iterator_with_snapshot;
    opt_bool_t background_purge_on_iterator_cleanup;
    opt_u64_t deadline;
    opt_u64_t io_timeout;
    opt_u64_t value_size_soft_limit;
    opt_u64_t max_skippable_internal_keys;
    opt_size_t readahead_size;
    opt_size_t merge_operand_count_threshold;
    opt_int_t read_tier;
    opt_int_t rate_limiter_priority;
} db_read_opts_t;

typedef struct {
    opt_bool_t sync;
    opt_bool_t disable_wal;
    opt_bool_t no_slowdown;
    opt_bool_t low_pri;
    opt_bool_t ignore_missing_column_families;
    opt_bool_t memtable_insert_hint_per_batch;
    opt_int_t rate_limiter_priority;
    opt_size_t protection_bytes_per_key;
} db_write_opts_t;

typedef struct {
    opt_int_t max_background_jobs;
    opt_u64_t max_total_wal_size;
    opt_unsigned_t stats_dump_period_sec;
    opt_u64_t delete_obsolete_files_period_micros;
    opt_int_t max_open_files;
    opt_bool_t avoid_unnecessary_blocking_io;
} db_maintenance_opts_t;

typedef struct {
    opt_size_t keep_log_file_num;
    opt_size_t max_log_file_size;
} db_logs_opts_t;

typedef struct {
    opt_size_t block_cache_size;
} db_cache_opts_t;

typedef struct {
    opt_int_t statistics_level;
} db_stats_opts_t;

typedef struct {
    opt_bool_t wait;
    opt_bool_t allow_write_stall;
} db_flush_opts_t;

typedef struct {
    opt_int_t max_background_jobs;
    opt_u64_t max_total_wal_size;
    opt_unsigned_t stats_dump_period_sec;
    opt_u64_t delete_obsolete_files_period_micros;
    opt_int_t max_open_files;
} db_mutable_opts_t;

typedef struct {
    cf_opts_t **cf_opts;
    size_t cf_count;

    db_write_opts_t **writer_opts;
    size_t writer_count;
    db_read_opts_t **reader_opts;
    size_t reader_count;

    db_maintenance_opts_t maintenance;
    db_logs_opts_t logs;
    db_cache_opts_t cache;
    db_stats_opts_t stats;
} db_opts_t;

typedef struct {
    const rocksdb_snapshot_t *ptr;
    size_t refs;
    uint8_t released;
} db_snapshot_entry_t;

typedef struct {
    rocksdb_column_family_handle_t **cf_handles;
    const char **cf_names;
    rocksdb_options_t **cf_options;
    size_t *cf_prefix_lens;
    size_t *cf_prefix_offsets;
    uint8_t *cf_comparators;
    size_t cf_count;
    rocksdb_readoptions_t **read_options;
    db_read_opts_t *reader_opts;
    size_t reader_count;
    rocksdb_writeoptions_t **write_options;
    db_write_opts_t *writer_opts;
    size_t writer_count;
    db_snapshot_entry_t *snapshots;
    size_t snapshot_count;
    pthread_mutex_t snapshots_mutex;
    rocksdb_t *instance;
    rocksdb_cache_t *shared_cache;
    rocksdb_options_t *options;
    uint8_t statistics_enabled;
} db_t;

db_t *db_open(const char *path, db_opts_t *cfg, char **err);

void db_apply_opts(rocksdb_options_t *opts, db_opts_t *cfg);

void db_close(db_t *db);

void db_cf_drop_and_recreate(db_t *db, uint8_t cf_index, char **err);

void db_set_options(db_t *db, db_mutable_opts_t *cfg, char **err);

void db_cf_set_options(db_t *db, uint8_t cf_index, cf_mutable_opts_t *cfg,
                       char **err);

void db_flush_wal(db_t *db, char **err);

void db_cf_flush(db_t *db, uint8_t cf_index, db_flush_opts_t *cfg, char **err);

void db_flush(db_t *db, db_flush_opts_t *cfg, char **err);

void db_is_valid(db_t *db, char **err);

void db_reader_is_valid(db_t *db, uint8_t reader_index, char **err);

void db_writer_is_valid(db_t *db, uint8_t writer_index, char **err);

void db_cf_is_valid(db_t *db, uint8_t cf_index, char **err);

const rocksdb_snapshot_t *db_snapshot_create(db_t *db, uint64_t *seq,
                                             char **err);

void db_snapshot_release(db_t *db, const rocksdb_snapshot_t *snapshot,
                         char **err);

rocksdb_readoptions_t *
db_read_options_acquire(db_t *db, uint8_t reader_index,
                        const rocksdb_snapshot_t *snapshot, char **err);

void db_read_options_release(db_t *db, uint8_t reader_index,
                             rocksdb_readoptions_t *opts,
                             const rocksdb_snapshot_t *snapshot);

rocksdb_writeoptions_t *db_write_options_acquire(db_t *db, uint8_t writer_index,
                                                 char **err);

void db_write_options_release(db_t *db, uint8_t writer_index,
                              rocksdb_writeoptions_t *opts);

#endif // STORAGE_ROCKSDB_CONNECTOR_DB_H_
