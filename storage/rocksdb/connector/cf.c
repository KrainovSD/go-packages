// Copyright 2026 KrainovSD
#include "cf.h"
#include "rocksdb_vendor/c.h"
#include <assert.h>
#include <inttypes.h>
#include <stdarg.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct prefix_state_t {
    size_t offset_bytes;
    size_t len_bytes;
    char name[30];
};

static const char *generic_prefix_name(void *state) {
    struct prefix_state_t *s = (struct prefix_state_t *)state;
    return s->name;
}

static char *generic_prefix_transform(void *state, const char *key,
                                      size_t length, size_t *dst_length) {
    struct prefix_state_t *s = (struct prefix_state_t *)state;
    size_t total = s->len_bytes + s->offset_bytes;
    if (length < total) {
        *dst_length = 0;
        return NULL;
    }
    *dst_length = s->len_bytes;
    return (char *)key + s->offset_bytes;
}

static unsigned char generic_prefix_in_domain(void *state, const char *key,
                                              size_t length) {
    struct prefix_state_t *s = (struct prefix_state_t *)state;
    size_t total = s->len_bytes + s->offset_bytes;
    return (length >= total) ? 1 : 0;
}

static void generic_prefix_destructor(void *state) { free(state); }

static rocksdb_slicetransform_t *create_generic_prefix(size_t len,
                                                       size_t offset) {
    if (len == 0) {
        return NULL;
    }
    struct prefix_state_t *state = malloc(sizeof(*state));
    if (!state) {
        return NULL;
    }
    state->len_bytes = len;
    state->offset_bytes = offset;
    snprintf(state->name, sizeof(state->name), "prefix_%zuB_%zuO", len, offset);
    return rocksdb_slicetransform_create(
        state, &generic_prefix_destructor, &generic_prefix_transform,
        &generic_prefix_in_domain, &generic_prefix_name);
}

struct comparator_state_t {
    uint8_t type;
    char name[30];
};

static int generic_comparator_compare(void *state, const char *ap, size_t alen,
                                      const char *bp, size_t blen) {
    struct comparator_state_t *s = (struct comparator_state_t *)state;
    switch (s->type) {
    case CF_COMPARATOR_U64_LE: {
        uint64_t a = le64toh(*(uint64_t *)ap);
        uint64_t b = le64toh(*(uint64_t *)bp);
        return a == b ? 0 : a > b ? 1 : -1;
    }
    default: {
        size_t min_len = alen < blen ? alen : blen;
        int cmp = memcmp(ap, bp, min_len);
        if (cmp != 0) {
            return cmp;
        }
        if (alen < blen)
            return -1;
        if (alen > blen)
            return 1;
        return 0;
    }
    }
}

static const char *generic_comparator_name(void *state) {
    struct comparator_state_t *s = (struct comparator_state_t *)state;
    return s->name;
}

static void generic_comparator_destructor(void *state) { free(state); }

static rocksdb_comparator_t *
create_generic_comparator(uint8_t comparator_type) {
    if (comparator_type == 0) {
        return NULL;
    }
    struct comparator_state_t *state = malloc(sizeof(*state));
    if (!state) {
        return NULL;
    }
    state->type = comparator_type;
    snprintf(state->name, sizeof(state->name), "comparator_%u",
             (unsigned)comparator_type);
    return rocksdb_comparator_create(state, &generic_comparator_destructor,
                                     &generic_comparator_compare,
                                     &generic_comparator_name);
}

static const int cf_default_compression_level = -32767;

static void cf_apply_compression_opts(rocksdb_options_t *opts,
                                      const compression_opts_t *co) {
    if (co == NULL) {
        return;
    }
    rocksdb_options_set_compression_options(
        opts, co->window_bits.has ? co->window_bits.v : -14,
        co->level.has ? co->level.v : cf_default_compression_level,
        co->strategy.has ? co->strategy.v : 0,
        co->max_dict_bytes.has ? co->max_dict_bytes.v : 0);
    if (co->zstd_max_train_bytes.has) {
        rocksdb_options_set_compression_options_zstd_max_train_bytes(
            opts, co->zstd_max_train_bytes.v);
    }
    if (co->use_zstd_dict_trainer.has) {
        rocksdb_options_set_compression_options_use_zstd_dict_trainer(
            opts, co->use_zstd_dict_trainer.v ? 1 : 0);
    }
    if (co->max_dict_buffer_bytes.has) {
        rocksdb_options_set_compression_options_max_dict_buffer_bytes(
            opts, co->max_dict_buffer_bytes.v);
    }
    if (co->parallel_threads.has) {
        rocksdb_options_set_compression_options_parallel_threads(
            opts, co->parallel_threads.v);
    }
}

static void
cf_apply_bottommost_compression(rocksdb_options_t *opts,
                                const bottommost_compression_opts_t *bo) {
    if (bo == NULL) {
        return;
    }
    if (bo->compression_type.has) {
        rocksdb_options_set_bottommost_compression(opts,
                                                   bo->compression_type.v);
    }
    const compression_opts_t *co = bo->opts;
    if (co == NULL) {
        return;
    }
    int force = bo->force.has && bo->force.v ? 1 : 0;
    rocksdb_options_set_bottommost_compression_options(
        opts, co->window_bits.has ? co->window_bits.v : -14,
        co->level.has ? co->level.v : cf_default_compression_level,
        co->strategy.has ? co->strategy.v : 0,
        co->max_dict_bytes.has ? co->max_dict_bytes.v : 0, force);
    if (co->zstd_max_train_bytes.has) {
        rocksdb_options_set_bottommost_compression_options_zstd_max_train_bytes(
            opts, co->zstd_max_train_bytes.v, force);
    }
    if (co->use_zstd_dict_trainer.has) {
        rocksdb_options_set_bottommost_compression_options_use_zstd_dict_trainer(
            opts, co->use_zstd_dict_trainer.v ? 1 : 0, force);
    }
    if (co->max_dict_buffer_bytes.has) {
        rocksdb_options_set_bottommost_compression_options_max_dict_buffer_bytes(
            opts, co->max_dict_buffer_bytes.v, force);
    }
}

static void cf_apply_opts(rocksdb_options_t *opts, cf_opts_t *cfg) {
    if (cfg == NULL) {
        return;
    }
    if (cfg->compaction.compaction_type.has) {
        uint64_t memory_budget = 0;
        if (cfg->compaction.memtable_memory_budget.has) {
            memory_budget = cfg->compaction.memtable_memory_budget.v;
        }
        switch (cfg->compaction.compaction_type.v) {
        case rocksdb_level_compaction:
            rocksdb_options_optimize_level_style_compaction(opts,
                                                            memory_budget);
            break;
        case rocksdb_universal_compaction:
            rocksdb_options_optimize_universal_style_compaction(opts,
                                                                memory_budget);
            break;
        }
    }
    if (cfg->memtable.write_buffer_size.has) {
        rocksdb_options_set_write_buffer_size(
            opts, cfg->memtable.write_buffer_size.v);
    }
    if (cfg->memtable.min_write_buffer_number_to_merge.has) {
        rocksdb_options_set_min_write_buffer_number_to_merge(
            opts, cfg->memtable.min_write_buffer_number_to_merge.v);
    }
    if (cfg->memtable.max_write_buffer_number.has) {
        rocksdb_options_set_max_write_buffer_number(
            opts, cfg->memtable.max_write_buffer_number.v);
    }

    if (cfg->compaction.target_file_size_base.has) {
        rocksdb_options_set_target_file_size_base(
            opts, cfg->compaction.target_file_size_base.v);
    }
    if (cfg->compaction.target_file_size_multiplier.has) {
        rocksdb_options_set_target_file_size_multiplier(
            opts, cfg->compaction.target_file_size_multiplier.v);
    }
    if (cfg->compaction.max_bytes_for_level_base.has) {
        rocksdb_options_set_max_bytes_for_level_base(
            opts, cfg->compaction.max_bytes_for_level_base.v);
    }
    if (cfg->compaction.max_bytes_for_level_multiplier.has) {
        rocksdb_options_set_max_bytes_for_level_multiplier(
            opts, cfg->compaction.max_bytes_for_level_multiplier.v);
    }
    if (cfg->compaction.level_compaction_dynamic_level_bytes.has) {
        rocksdb_options_set_level_compaction_dynamic_level_bytes(
            opts,
            cfg->compaction.level_compaction_dynamic_level_bytes.v ? 1 : 0);
    }

    if (cfg->compaction.level0_file_num_compaction_trigger.has) {
        rocksdb_options_set_level0_file_num_compaction_trigger(
            opts, cfg->compaction.level0_file_num_compaction_trigger.v);
    }
    if (cfg->compaction.level0_slowdown_writes_trigger.has) {
        rocksdb_options_set_level0_slowdown_writes_trigger(
            opts, cfg->compaction.level0_slowdown_writes_trigger.v);
    }
    if (cfg->compaction.level0_stop_writes_trigger.has) {
        rocksdb_options_set_level0_stop_writes_trigger(
            opts, cfg->compaction.level0_stop_writes_trigger.v);
    }

    if (cfg->compression.per_level != NULL &&
        cfg->compression.per_level_size > 0) {
        rocksdb_options_set_compression_per_level(
            opts, cfg->compression.per_level, cfg->compression.per_level_size);
    } else if (cfg->compression.compression_type.has) {
        rocksdb_options_set_compression(opts,
                                        cfg->compression.compression_type.v);
    }
    cf_apply_compression_opts(opts, cfg->compression.opts);
    cf_apply_bottommost_compression(opts, cfg->compression.bottommost);

    if (cfg->ttl.has) {
        rocksdb_options_set_ttl(opts, cfg->ttl.v);
    }
}

static void cf_set_block_based_table_opts(rocksdb_options_t *opts,
                                          cf_table_opts_t *cfg,
                                          rocksdb_cache_t *shared_cache) {
    if (cfg == NULL && shared_cache == NULL) {
        return;
    }
    rocksdb_block_based_table_options_t *table_opts =
        rocksdb_block_based_options_create();
    if (cfg != NULL && cfg->bloom_bits_per_key.has) {
        rocksdb_block_based_options_set_filter_policy(
            table_opts,
            rocksdb_filterpolicy_create_bloom_full(cfg->bloom_bits_per_key.v));
        if (cfg->bloom_whole_key_filtering.has) {
            rocksdb_block_based_options_set_whole_key_filtering(
                table_opts, cfg->bloom_whole_key_filtering.v ? 1 : 0);
        }
    }
    if (cfg != NULL && cfg->block_size.has) {
        rocksdb_block_based_options_set_block_size(table_opts,
                                                   cfg->block_size.v);
    }
    rocksdb_cache_t *cache = NULL;
    if (cfg != NULL && cfg->block_cache_size.has) {
        cache = rocksdb_cache_create_lru(cfg->block_cache_size.v);
        rocksdb_block_based_options_set_block_cache(table_opts, cache);
    } else if (shared_cache != NULL) {
        rocksdb_block_based_options_set_block_cache(table_opts, shared_cache);
    }

    rocksdb_options_set_block_based_table_factory(opts, table_opts);
    rocksdb_block_based_options_destroy(table_opts);
    if (cache != NULL) {
        rocksdb_cache_destroy(cache);
    }
}

rocksdb_options_t *cf_create(cf_opts_t *cfg, rocksdb_cache_t *shared_cache) {
    rocksdb_options_t *opts = rocksdb_options_create();
    cf_apply_opts(opts, cfg);
    cf_set_block_based_table_opts(opts, cfg->table, shared_cache);
    if (cfg->merge_factory != NULL) {
        rocksdb_mergeoperator_t *(*factory)(void) = cfg->merge_factory;
        rocksdb_options_set_merge_operator(opts, factory());
    }
    rocksdb_slicetransform_t *prefixer =
        create_generic_prefix(cfg->prefix_len, cfg->prefix_offset);
    if (prefixer != NULL) {
        rocksdb_options_set_prefix_extractor(opts, prefixer);
    }
    rocksdb_comparator_t *comparator =
        create_generic_comparator(cfg->comparator_type);
    if (comparator != NULL) {
        rocksdb_options_set_comparator(opts, comparator);
    }
    return opts;
}

static const char *cf_compression_name(int compression) {
    switch (compression) {
    case rocksdb_no_compression:
        return "kNoCompression";
    case rocksdb_snappy_compression:
        return "kSnappyCompression";
    case rocksdb_zlib_compression:
        return "kZlibCompression";
    case rocksdb_bz2_compression:
        return "kBZip2Compression";
    case rocksdb_lz4_compression:
        return "kLZ4Compression";
    case rocksdb_lz4hc_compression:
        return "kLZ4HCCompression";
    case rocksdb_xpress_compression:
        return "kXpressCompression";
    case rocksdb_zstd_compression:
        return "kZSTD";
    default:
        return NULL;
    }
}

typedef struct {
    char *buf;
    size_t buflen;
    size_t offset;
} str_writer_t;

static bool str_appendf(str_writer_t *w, const char *fmt, ...) {
    va_list args;
    va_start(args, fmt);
    int written =
        vsnprintf(w->buf + w->offset, w->buflen - w->offset, fmt, args);
    va_end(args);
    if (written < 0 || (size_t)written >= w->buflen - w->offset) {
        return false;
    }
    w->offset += (size_t)written;
    return true;
}

static bool compression_fields_to_str(const compression_opts_t *co,
                                      str_writer_t *w) {
    if (co->window_bits.has &&
        !str_appendf(w, "window_bits=%d;", co->window_bits.v)) {
        return false;
    }
    if (co->level.has && !str_appendf(w, "level=%d;", co->level.v)) {
        return false;
    }
    if (co->strategy.has && !str_appendf(w, "strategy=%d;", co->strategy.v)) {
        return false;
    }
    if (co->max_dict_bytes.has &&
        !str_appendf(w, "max_dict_bytes=%d;", co->max_dict_bytes.v)) {
        return false;
    }
    if (co->zstd_max_train_bytes.has &&
        !str_appendf(w, "zstd_max_train_bytes=%d;",
                     co->zstd_max_train_bytes.v)) {
        return false;
    }
    if (co->use_zstd_dict_trainer.has &&
        !str_appendf(w, "use_zstd_dict_trainer=%s;",
                     co->use_zstd_dict_trainer.v ? "true" : "false")) {
        return false;
    }
    if (co->max_dict_buffer_bytes.has &&
        !str_appendf(w, "max_dict_buffer_bytes=%" PRIu64 ";",
                     co->max_dict_buffer_bytes.v)) {
        return false;
    }
    if (co->parallel_threads.has &&
        !str_appendf(w, "parallel_threads=%d;", co->parallel_threads.v)) {
        return false;
    }
    return true;
}

static bool compression_opts_to_str(const compression_opts_t *co, char *buf,
                                    size_t buflen) {}

void cf_set_options(rocksdb_t *db, rocksdb_column_family_handle_t *handle,
                    cf_mutable_opts_t *cfg, char **err) {
    if (err) {
        *err = NULL;
    }
    if (cfg == NULL) {
        return;
    }
    opts_kv_t kv = {0};
    opts_kv_add_size(&kv, "write_buffer_size", cfg->memtable.write_buffer_size);
    opts_kv_add_int(&kv, "max_write_buffer_number",
                    cfg->memtable.max_write_buffer_number);
    opts_kv_add_u64(&kv, "target_file_size_base",
                    cfg->compaction.target_file_size_base);
    opts_kv_add_int(&kv, "target_file_size_multiplier",
                    cfg->compaction.target_file_size_multiplier);
    opts_kv_add_u64(&kv, "max_bytes_for_level_base",
                    cfg->compaction.max_bytes_for_level_base);
    opts_kv_add_double(&kv, "max_bytes_for_level_multiplier",
                       cfg->compaction.max_bytes_for_level_multiplier);
    opts_kv_add_int(&kv, "level0_file_num_compaction_trigger",
                    cfg->compaction.level0_file_num_compaction_trigger);
    opts_kv_add_int(&kv, "level0_slowdown_writes_trigger",
                    cfg->compaction.level0_slowdown_writes_trigger);
    opts_kv_add_int(&kv, "level0_stop_writes_trigger",
                    cfg->compaction.level0_stop_writes_trigger);
    if (cfg->compression.compression_type.has) {
        const char *name =
            cf_compression_name(cfg->compression.compression_type.v);
        if (name == NULL) {
            *err = strdup("unknown compression type");
            return;
        }
        opts_kv_add_str(&kv, "compression", name);
    }
    if (cfg->compression.per_level != NULL &&
        cfg->compression.per_level_size > 0) {
        char value[OPTS_KV_VALUE_MAX];
        str_writer_t w = {value, sizeof(value), 0};
        for (size_t i = 0; i < cfg->compression.per_level_size; i++) {
            const char *name =
                cf_compression_name(cfg->compression.per_level[i]);
            if (name == NULL) {
                *err = strdup("unknown compression type in compression levels");
                return;
            }
            if (!str_appendf(&w, "%s%s", i > 0 ? ":" : "", name)) {
                *err = strdup("compression levels string is too long");
                return;
            }
        }
        opts_kv_add_str(&kv, "compression_per_level", value);
    }
    if (cfg->compression.opts != NULL) {
        char value[OPTS_KV_VALUE_MAX];
        str_writer_t w = {value, sizeof(value), 0};
        if (!str_appendf(&w, "{") ||
            !compression_fields_to_str(cfg->compression.opts, &w) ||
            !str_appendf(&w, "}")) {
            *err = strdup("compression opts string is too long");
            return;
        }
        opts_kv_add_str(&kv, "compression_opts", value);
    }
    if (cfg->compression.bottommost != NULL) {
        const bottommost_compression_opts_t *bottommost =
            cfg->compression.bottommost;
        if (bottommost->compression_type.has) {
            const char *name =
                cf_compression_name(bottommost->compression_type.v);
            if (name == NULL) {
                *err = strdup("unknown bottommost compression type");
                return;
            }
            opts_kv_add_str(&kv, "bottommost_compression", name);
        }
        if (bottommost->opts != NULL) {
            char value[OPTS_KV_VALUE_MAX];
            str_writer_t w = {value, sizeof(value), 0};
            const char *enabled =
                bottommost->force.has && bottommost->force.v ? "true" : "false";
            if (!str_appendf(&w, "{") ||
                !compression_fields_to_str(bottommost->opts, &w) ||
                !str_appendf(&w, "enabled=%s;}", enabled)) {
                *err = strdup("bottommost compression opts string is too long");
                return;
            }
            opts_kv_add_str(&kv, "bottommost_compression_opts", value);
        }
    }
    opts_kv_add_u64(&kv, "ttl", cfg->ttl);
    if (kv.count == 0) {
        return;
    }
    rocksdb_set_options_cf(db, handle, kv.count, kv.keys, kv.values, err);
}
