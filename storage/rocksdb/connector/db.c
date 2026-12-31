// Copyright 2026 KrainovSD
#include "db.h"
#include "cf.h"
#include "rocksdb_vendor/c.h"
#include <assert.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

void db_apply_opts(rocksdb_options_t *opts, db_opts_t *cfg) {
    if (cfg == NULL) {
        return;
    }
    if (cfg->maintenance.max_background_jobs.has) {
        rocksdb_options_set_max_background_jobs(
            opts, cfg->maintenance.max_background_jobs.v);
    } else {
        int64_t cpus = sysconf(_SC_NPROCESSORS_ONLN);
        rocksdb_options_set_max_background_jobs(opts, cpus);
    }
    if (cfg->maintenance.max_total_wal_size.has) {
        rocksdb_options_set_max_total_wal_size(
            opts, cfg->maintenance.max_total_wal_size.v);
    }
    if (cfg->maintenance.avoid_unnecessary_blocking_io.has) {
        rocksdb_options_set_avoid_unnecessary_blocking_io(
            opts, cfg->maintenance.avoid_unnecessary_blocking_io.v ? 1 : 0);
    }
    if (cfg->logs.keep_log_file_num.has) {
        rocksdb_options_set_keep_log_file_num(opts,
                                              cfg->logs.keep_log_file_num.v);
    }
    if (cfg->logs.max_log_file_size.has) {
        rocksdb_options_set_max_log_file_size(opts,
                                              cfg->logs.max_log_file_size.v);
    }
    if (cfg->maintenance.stats_dump_period_sec.has) {
        rocksdb_options_set_stats_dump_period_sec(
            opts, cfg->maintenance.stats_dump_period_sec.v);
    }
    if (cfg->maintenance.delete_obsolete_files_period_micros.has) {
        rocksdb_options_set_delete_obsolete_files_period_micros(
            opts, cfg->maintenance.delete_obsolete_files_period_micros.v);
    }

    if (cfg->maintenance.max_open_files.has) {
        rocksdb_options_set_max_open_files(opts,
                                           cfg->maintenance.max_open_files.v);
    }
}

static rocksdb_readoptions_t *db_create_reader(db_read_opts_t *opts) {
    rocksdb_readoptions_t *reader = rocksdb_readoptions_create();
    if (opts->fill_cache.has) {
        rocksdb_readoptions_set_fill_cache(reader, opts->fill_cache.v ? 1 : 0);
    }
    if (opts->verify_checksums.has) {
        rocksdb_readoptions_set_verify_checksums(
            reader, opts->verify_checksums.v ? 1 : 0);
    }
    if (opts->total_order_seek.has) {
        rocksdb_readoptions_set_total_order_seek(
            reader, opts->total_order_seek.v ? 1 : 0);
    }
    if (opts->prefix_same_as_start.has) {
        rocksdb_readoptions_set_prefix_same_as_start(
            reader, opts->prefix_same_as_start.v ? 1 : 0);
    }
    if (opts->tailing.has) {
        rocksdb_readoptions_set_tailing(reader, opts->tailing.v ? 1 : 0);
    }
    if (opts->pin_data.has) {
        rocksdb_readoptions_set_pin_data(reader, opts->pin_data.v ? 1 : 0);
    }
    if (opts->auto_prefix_mode.has) {
        rocksdb_readoptions_set_auto_prefix_mode(
            reader, opts->auto_prefix_mode.v ? 1 : 0);
    }
    if (opts->ignore_range_deletions.has) {
        rocksdb_readoptions_set_ignore_range_deletions(
            reader, opts->ignore_range_deletions.v ? 1 : 0);
    }
    if (opts->async_io.has) {
        rocksdb_readoptions_set_async_io(reader, opts->async_io.v ? 1 : 0);
    }
    if (opts->optimize_multiget_for_io.has) {
        rocksdb_readoptions_set_optimize_multiget_for_io(
            reader, opts->optimize_multiget_for_io.v ? 1 : 0);
    }
    if (opts->adaptive_readahead.has) {
        rocksdb_readoptions_set_adaptive_readahead(
            reader, opts->adaptive_readahead.v ? 1 : 0);
    }
    if (opts->auto_readahead_size.has) {
        rocksdb_readoptions_set_auto_readahead_size(
            reader, opts->auto_readahead_size.v ? 1 : 0);
    }
    if (opts->allow_unprepared_value.has) {
        rocksdb_readoptions_set_allow_unprepared_value(
            reader, opts->allow_unprepared_value.v ? 1 : 0);
    }
    if (opts->auto_refresh_iterator_with_snapshot.has) {
        rocksdb_readoptions_set_auto_refresh_iterator_with_snapshot(
            reader, opts->auto_refresh_iterator_with_snapshot.v ? 1 : 0);
    }
    if (opts->background_purge_on_iterator_cleanup.has) {
        rocksdb_readoptions_set_background_purge_on_iterator_cleanup(
            reader, opts->background_purge_on_iterator_cleanup.v ? 1 : 0);
    }
    if (opts->deadline.has) {
        rocksdb_readoptions_set_deadline(reader, opts->deadline.v);
    }
    if (opts->io_timeout.has) {
        rocksdb_readoptions_set_io_timeout(reader, opts->io_timeout.v);
    }
    if (opts->read_tier.has) {
        rocksdb_readoptions_set_read_tier(reader, opts->read_tier.v);
    }
    if (opts->rate_limiter_priority.has) {
        rocksdb_readoptions_set_rate_limiter_priority(
            reader, opts->rate_limiter_priority.v);
    }
    if (opts->value_size_soft_limit.has) {
        rocksdb_readoptions_set_value_size_soft_limit(
            reader, opts->value_size_soft_limit.v);
    }
    if (opts->readahead_size.has) {
        rocksdb_readoptions_set_readahead_size(reader, opts->readahead_size.v);
    }
    if (opts->max_skippable_internal_keys.has) {
        rocksdb_readoptions_set_max_skippable_internal_keys(
            reader, opts->max_skippable_internal_keys.v);
    }
    if (opts->merge_operand_count_threshold.has) {
        rocksdb_readoptions_set_merge_operand_count_threshold(
            reader, opts->merge_operand_count_threshold.v);
    }
    return reader;
}

static rocksdb_writeoptions_t *db_create_writer(db_write_opts_t *opts) {
    rocksdb_writeoptions_t *writer = rocksdb_writeoptions_create();
    if (opts->sync.has) {
        rocksdb_writeoptions_set_sync(writer, opts->sync.v ? 1 : 0);
    }
    if (opts->disable_wal.has) {
        rocksdb_writeoptions_disable_WAL(writer, opts->disable_wal.v ? 1 : 0);
    }
    if (opts->no_slowdown.has) {
        rocksdb_writeoptions_set_no_slowdown(writer,
                                             opts->no_slowdown.v ? 1 : 0);
    }
    if (opts->low_pri.has) {
        rocksdb_writeoptions_set_low_pri(writer, opts->low_pri.v ? 1 : 0);
    }
    if (opts->ignore_missing_column_families.has) {
        rocksdb_writeoptions_set_ignore_missing_column_families(
            writer, opts->ignore_missing_column_families.v ? 1 : 0);
    }
    if (opts->memtable_insert_hint_per_batch.has) {
        rocksdb_writeoptions_set_memtable_insert_hint_per_batch(
            writer, opts->memtable_insert_hint_per_batch.v ? 1 : 0);
    }
    if (opts->rate_limiter_priority.has) {
        rocksdb_writeoptions_set_rate_limiter_priority(
            writer, opts->rate_limiter_priority.v);
    }
    if (opts->protection_bytes_per_key.has) {
        rocksdb_writeoptions_set_protection_bytes_per_key(
            writer, opts->protection_bytes_per_key.v);
    }
    return writer;
}

static db_read_opts_t *db_copy_reader_opts(db_opts_t *cfg, size_t count) {
    if (count == 0) {
        return NULL;
    }
    db_read_opts_t *copy = calloc(count, sizeof(*copy));
    if (!copy) {
        return NULL;
    }
    for (size_t i = 0; i < count; i++) {
        copy[i] = *cfg->reader_opts[i];
    }
    return copy;
}

static db_write_opts_t *db_copy_writer_opts(db_opts_t *cfg, size_t count) {
    if (count == 0) {
        return NULL;
    }
    db_write_opts_t *copy = calloc(count, sizeof(*copy));
    if (!copy) {
        return NULL;
    }
    for (size_t i = 0; i < count; i++) {
        copy[i] = *cfg->writer_opts[i];
    }
    return copy;
}

db_t *db_open(const char *path, db_opts_t *cfg, char **err) {
    if (err) {
        *err = NULL;
    }
    if (path == NULL || strlen(path) == 0) {
        *err = strdup("path cannot be NULL");
        return NULL;
    }
    if (cfg == NULL) {
        *err = strdup("db config must not be NULL");
        return NULL;
    }
    if (cfg->cf_count == 0 || cfg->cf_opts == NULL) {
        *err = strdup("cf confgs must not be NULL");
        return NULL;
    }
    if (cfg->stats.statistics_level.has &&
        (cfg->stats.statistics_level.v < 0 ||
         cfg->stats.statistics_level.v > 5)) {
        *err = strdup("statistics level must be in range 0-5");
        return NULL;
    }
    size_t cf_total = cfg->cf_count + 1;
    db_t *db = calloc(1, sizeof(*db));
    if (!db) {
        *err = strdup("oom");
        return NULL;
    }
    if (pthread_mutex_init(&db->snapshots_mutex, NULL) != 0) {
        free(db);
        *err = strdup("snapshots mutex init failed");
        return NULL;
    }
    db->cf_count = cf_total;
    db->reader_count = cfg->reader_count;
    db->writer_count = cfg->writer_count;
    db->cf_handles = calloc(cf_total, sizeof *db->cf_handles);
    db->cf_names = calloc(cf_total, sizeof *db->cf_names);
    db->cf_options = calloc(cf_total, sizeof *db->cf_options);
    db->cf_prefix_lens = calloc(cf_total, sizeof *db->cf_prefix_lens);
    db->cf_prefix_offsets = calloc(cf_total, sizeof *db->cf_prefix_offsets);
    db->cf_comparators = calloc(cf_total, sizeof *db->cf_comparators);
    db->read_options = malloc(db->reader_count * sizeof(*db->read_options));
    db->write_options = malloc(db->writer_count * sizeof(*db->write_options));
    if (!db->cf_handles || !db->cf_names || !db->cf_options ||
        !db->cf_prefix_lens || !db->cf_prefix_offsets || !db->cf_comparators ||
        !db->read_options || !db->write_options) {
        *err = strdup("oom");
        return NULL;
    }
    db->reader_opts = db_copy_reader_opts(cfg, db->reader_count);
    db->writer_opts = db_copy_writer_opts(cfg, db->writer_count);
    if ((db->reader_count > 0 && !db->reader_opts) ||
        (db->writer_count > 0 && !db->writer_opts)) {
        *err = strdup("oom");
        return NULL;
    }
    if (cfg->cache.block_cache_size.has) {
        db->shared_cache =
            rocksdb_cache_create_lru(cfg->cache.block_cache_size.v);
        if (db->shared_cache == NULL) {
            *err = strdup("oom");
            return NULL;
        }
    }
    cf_opts_t default_opts = {.name = "default"};
    db->cf_names[0] = strdup(default_opts.name);
    db->cf_options[0] = cf_create(&default_opts, db->shared_cache);
    for (size_t i = 0; i < cfg->cf_count; i++) {
        db->cf_names[i + 1] = strdup(cfg->cf_opts[i]->name);
        db->cf_options[i + 1] = cf_create(cfg->cf_opts[i], db->shared_cache);
        db->cf_prefix_lens[i + 1] = cfg->cf_opts[i]->prefix_len;
        db->cf_prefix_offsets[i + 1] = cfg->cf_opts[i]->prefix_offset;
        db->cf_comparators[i + 1] = cfg->cf_opts[i]->comparator_type;
    }
    for (size_t i = 0; i < db->reader_count; i++) {
        db->read_options[i] = db_create_reader(cfg->reader_opts[i]);
    }
    for (size_t i = 0; i < db->writer_count; i++) {
        db->write_options[i] = db_create_writer(cfg->writer_opts[i]);
    }
    rocksdb_options_t *opts = rocksdb_options_create();
    rocksdb_options_set_create_if_missing(opts, 1);
    rocksdb_options_set_create_missing_column_families(opts, 1);
    db_apply_opts(opts, cfg);
    if (cfg->stats.statistics_level.has && cfg->stats.statistics_level.v > 0) {
        rocksdb_options_enable_statistics(opts);
        rocksdb_options_set_statistics_level(opts,
                                             cfg->stats.statistics_level.v);
        db->statistics_enabled = 1;
    }
    db->options = opts;
    db->instance = rocksdb_open_column_families(
        opts, path, cf_total, db->cf_names,
        (const rocksdb_options_t *const *)db->cf_options, db->cf_handles, err);
    if (db->instance == NULL) {
        free(db->cf_handles);
        db->cf_handles = NULL;
        db_close(db);
        if (!*err) {
            *err = strdup("rocksdb_open_column_families failed");
        }
        return NULL;
    }
    return db;
}

void db_close(db_t *db) {
    if (db == NULL) {
        return;
    }
    if (db->cf_handles != NULL) {
        for (size_t i = 0; i < db->cf_count; i++) {
            rocksdb_column_family_handle_destroy(db->cf_handles[i]);
            db->cf_handles[i] = NULL;
        }
        free(db->cf_handles);
        db->cf_handles = NULL;
    }
    if (db->cf_names != NULL) {
        for (size_t i = 0; i < db->cf_count; i++) {
            free((void *)db->cf_names[i]);
            db->cf_names[i] = NULL;
        }
        free(db->cf_names);
        db->cf_names = NULL;
    }
    if (db->cf_options != NULL) {
        for (size_t i = 0; i < db->cf_count; i++) {
            rocksdb_options_destroy(db->cf_options[i]);
            db->cf_options[i] = NULL;
        }
        free(db->cf_options);
        db->cf_options = NULL;
    }
    if (db->cf_prefix_lens != NULL) {
        free(db->cf_prefix_lens);
        db->cf_prefix_lens = NULL;
    }
    if (db->cf_prefix_offsets != NULL) {
        free(db->cf_prefix_offsets);
        db->cf_prefix_offsets = NULL;
    }
    if (db->cf_comparators != NULL) {
        free(db->cf_comparators);
        db->cf_comparators = NULL;
    }
    if (db->read_options != NULL) {
        for (size_t i = 0; i < db->reader_count; i++) {
            rocksdb_readoptions_destroy(db->read_options[i]);
            db->read_options[i] = NULL;
        }
        free(db->read_options);
        db->read_options = NULL;
    }
    if (db->write_options != NULL) {
        for (size_t i = 0; i < db->writer_count; i++) {
            rocksdb_writeoptions_destroy(db->write_options[i]);
            db->write_options[i] = NULL;
        }
        free(db->write_options);
        db->write_options = NULL;
    }
    if (db->reader_opts != NULL) {
        free(db->reader_opts);
        db->reader_opts = NULL;
    }
    if (db->writer_opts != NULL) {
        free(db->writer_opts);
        db->writer_opts = NULL;
    }
    if (db->snapshots != NULL) {
        pthread_mutex_lock(&db->snapshots_mutex);
        for (size_t i = 0; i < db->snapshot_count; i++) {
            rocksdb_release_snapshot(db->instance, db->snapshots[i].ptr);
        }
        free(db->snapshots);
        db->snapshots = NULL;
        db->snapshot_count = 0;
        pthread_mutex_unlock(&db->snapshots_mutex);
    }
    pthread_mutex_destroy(&db->snapshots_mutex);
    if (db->instance != NULL) {
        rocksdb_close(db->instance);
        db->instance = NULL;
    }
    if (db->options != NULL) {
        rocksdb_options_destroy(db->options);
        db->options = NULL;
    }
    if (db->shared_cache != NULL) {
        rocksdb_cache_destroy(db->shared_cache);
        db->shared_cache = NULL;
    }
    free(db);
}

void db_cf_drop_and_recreate(db_t *db, uint8_t cf_index, char **err) {
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    if (cf_index == 0) {
        *err = strdup("invalid cf index: 0 is default, it can't be dropped");
        return;
    }
    db_cf_is_valid(db, cf_index, err);
    if (*err) {
        return;
    }
    rocksdb_drop_column_family(db->instance, db->cf_handles[cf_index], err);
    if (*err) {
        return;
    }
    rocksdb_column_family_handle_destroy(db->cf_handles[cf_index]);
    db->cf_handles[cf_index] = NULL;
    db->cf_handles[cf_index] = rocksdb_create_column_family(
        db->instance, db->cf_options[cf_index], db->cf_names[cf_index], err);
    if (*err) {
        db->cf_handles[cf_index] = NULL;
    }
}

void db_set_options(db_t *db, db_mutable_opts_t *cfg, char **err) {
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    if (cfg == NULL) {
        return;
    }
    opts_kv_t kv = {0};
    opts_kv_add_int(&kv, "max_background_jobs", cfg->max_background_jobs);
    opts_kv_add_u64(&kv, "max_total_wal_size", cfg->max_total_wal_size);
    opts_kv_add_unsigned(&kv, "stats_dump_period_sec",
                         cfg->stats_dump_period_sec);
    opts_kv_add_u64(&kv, "delete_obsolete_files_period_micros",
                    cfg->delete_obsolete_files_period_micros);
    opts_kv_add_int(&kv, "max_open_files", cfg->max_open_files);
    if (kv.count == 0) {
        return;
    }
    rocksdb_set_db_options(db->instance, kv.count, kv.keys, kv.values, err);
}

void db_cf_set_options(db_t *db, uint8_t cf_index, cf_mutable_opts_t *cfg,
                       char **err) {
    if (err) {
        *err = NULL;
    }
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    db_cf_is_valid(db, cf_index, err);
    if (*err) {
        return;
    }
    cf_set_options(db->instance, db->cf_handles[cf_index], cfg, err);
}

void db_is_valid(db_t *db, char **err) {
    if (db == NULL || db->instance == NULL) {
        *err = strdup("db is not open");
    }
}

void db_reader_is_valid(db_t *db, uint8_t reader_index, char **err) {
    if (db == NULL || reader_index >= db->reader_count) {
        *err = strdup("reader index out of range");
    }
}

void db_writer_is_valid(db_t *db, uint8_t writer_index, char **err) {
    if (db == NULL || writer_index >= db->writer_count) {
        *err = strdup("writer index out of range");
    }
}

void db_cf_is_valid(db_t *db, uint8_t cf_index, char **err) {
    if (db == NULL || cf_index >= db->cf_count) {
        *err = strdup("cf index out of range");
    }
}

static db_snapshot_entry_t *
db_get_snapshot_entry(db_t *db, const rocksdb_snapshot_t *snapshot) {
    for (size_t i = 0; i < db->snapshot_count; i++) {
        if (db->snapshots[i].ptr == snapshot) {
            return &db->snapshots[i];
        }
    }
    return NULL;
}

static void db_remove_snapshot_entry(db_t *db, db_snapshot_entry_t *entry) {
    size_t i = (size_t)(entry - db->snapshots);
    memmove(db->snapshots + i, db->snapshots + i + 1,
            (db->snapshot_count - i - 1) * sizeof(*db->snapshots));
    db->snapshot_count--;
}

const rocksdb_snapshot_t *db_snapshot_create(db_t *db, uint64_t *seq,
                                             char **err) {
    if (err) {
        *err = NULL;
    }
    db_is_valid(db, err);
    if (*err) {
        return NULL;
    }
    const rocksdb_snapshot_t *snapshot = rocksdb_create_snapshot(db->instance);
    if (snapshot == NULL) {
        *err = strdup("snapshot is not supported (inplace_update enabled?)");
        return NULL;
    }
    pthread_mutex_lock(&db->snapshots_mutex);
    db_snapshot_entry_t *entries = realloc(
        db->snapshots, (db->snapshot_count + 1) * sizeof(*db->snapshots));
    if (!entries) {
        pthread_mutex_unlock(&db->snapshots_mutex);
        rocksdb_release_snapshot(db->instance, snapshot);
        *err = strdup("oom");
        return NULL;
    }
    db->snapshots = entries;
    db->snapshots[db->snapshot_count] = (db_snapshot_entry_t){snapshot, 1, 0};
    db->snapshot_count++;
    pthread_mutex_unlock(&db->snapshots_mutex);
    if (seq != NULL) {
        *seq = rocksdb_snapshot_get_sequence_number(snapshot);
    }
    return snapshot;
}

void db_snapshot_release(db_t *db, const rocksdb_snapshot_t *snapshot,
                         char **err) {
    if (err) {
        *err = NULL;
    }
    if (db == NULL || snapshot == NULL) {
        return;
    }
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    pthread_mutex_lock(&db->snapshots_mutex);
    db_snapshot_entry_t *entry = db_get_snapshot_entry(db, snapshot);
    if (entry == NULL) {
        pthread_mutex_unlock(&db->snapshots_mutex);
        *err = strdup("snapshot does not belong to this db or has been "
                      "released");
        return;
    }
    entry->released = 1;
    if (entry->refs > 0) {
        entry->refs--;
    }
    if (entry->refs == 0) {
        db_remove_snapshot_entry(db, entry);
        pthread_mutex_unlock(&db->snapshots_mutex);
        rocksdb_release_snapshot(db->instance, snapshot);
        return;
    }
    pthread_mutex_unlock(&db->snapshots_mutex);
}

rocksdb_readoptions_t *
db_read_options_acquire(db_t *db, uint8_t reader_index,
                        const rocksdb_snapshot_t *snapshot, char **err) {
    db_reader_is_valid(db, reader_index, err);
    if (*err) {
        return NULL;
    }
    if (snapshot == NULL) {
        return db->read_options[reader_index];
    }
    pthread_mutex_lock(&db->snapshots_mutex);
    db_snapshot_entry_t *entry = db_get_snapshot_entry(db, snapshot);
    if (entry == NULL || entry->released) {
        pthread_mutex_unlock(&db->snapshots_mutex);
        *err = strdup("snapshot does not belong to this db or has been "
                      "released");
        return NULL;
    }
    entry->refs++;
    pthread_mutex_unlock(&db->snapshots_mutex);
    rocksdb_readoptions_t *cloned =
        db_create_reader(&db->reader_opts[reader_index]);
    if (!cloned) {
        db_read_options_release(db, reader_index, cloned, snapshot);
        *err = strdup("oom");
        return NULL;
    }
    rocksdb_readoptions_set_snapshot(cloned, snapshot);
    return cloned;
}

void db_read_options_release(db_t *db, uint8_t reader_index,
                             rocksdb_readoptions_t *opts,
                             const rocksdb_snapshot_t *snapshot) {
    if (opts != NULL && opts != db->read_options[reader_index]) {
        rocksdb_readoptions_destroy(opts);
    }
    if (snapshot != NULL) {
        pthread_mutex_lock(&db->snapshots_mutex);
        db_snapshot_entry_t *entry = db_get_snapshot_entry(db, snapshot);
        if (entry != NULL && entry->refs > 0) {
            entry->refs--;
            if (entry->released && entry->refs == 0) {
                db_remove_snapshot_entry(db, entry);
                pthread_mutex_unlock(&db->snapshots_mutex);
                rocksdb_release_snapshot(db->instance, snapshot);
                return;
            }
        }
        pthread_mutex_unlock(&db->snapshots_mutex);
    }
}

rocksdb_writeoptions_t *db_write_options_acquire(db_t *db, uint8_t writer_index,
                                                 char **err) {
    return db->write_options[writer_index];
}

void db_write_options_release(db_t *db, uint8_t writer_index,
                              rocksdb_writeoptions_t *opts) {
    if (opts != NULL && opts != db->write_options[writer_index]) {
        rocksdb_writeoptions_destroy(opts);
    }
}

void db_flush_wal(db_t *db, char **err) {
    if (err) {
        *err = NULL;
    }
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    rocksdb_flush_wal(db->instance, 1, err);
}

static void db_apply_flush_opts(rocksdb_flushoptions_t *opts,
                                db_flush_opts_t *cfg) {
    if (cfg->wait.has) {
        rocksdb_flushoptions_set_wait(opts, cfg->wait.v ? 1 : 0);
    }
    if (cfg->allow_write_stall.has) {
        rocksdb_flushoptions_set_allow_write_stall(
            opts, cfg->allow_write_stall.v ? 1 : 0);
    }
}

void db_cf_flush(db_t *db, uint8_t cf_index, db_flush_opts_t *cfg, char **err) {
    if (err) {
        *err = NULL;
    }
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    db_cf_is_valid(db, cf_index, err);
    if (*err) {
        return;
    }
    rocksdb_flushoptions_t *opts = rocksdb_flushoptions_create();
    if (opts == NULL) {
        *err = strdup("oom");
        return;
    }
    if (cfg != NULL) {
        db_apply_flush_opts(opts, cfg);
    }
    rocksdb_flush_cf(db->instance, opts, db->cf_handles[cf_index], err);
    rocksdb_flushoptions_destroy(opts);
}

void db_flush(db_t *db, db_flush_opts_t *cfg, char **err) {
    if (err) {
        *err = NULL;
    }
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    rocksdb_flushoptions_t *opts = rocksdb_flushoptions_create();
    if (opts == NULL) {
        *err = strdup("oom");
        return;
    }
    if (cfg != NULL) {
        db_apply_flush_opts(opts, cfg);
    }
    rocksdb_flushoptions_set_force_atomic_flush(opts, 1);
    rocksdb_flush(db->instance, opts, err);
    rocksdb_flushoptions_destroy(opts);
}
