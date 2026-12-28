// Copyright 2026 KrainovSD
#include "migrate.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

size_t mig_list_cf_names(const char *path, db_opts_t *cfg, char ***names_out,
                         char **err) {
    if (err) {
        *err = NULL;
    }
    if (path == NULL || strlen(path) == 0) {
        *err = strdup("path cannot be NULL");
        return 0;
    }
    if (names_out == NULL || cfg == NULL) {
        *err = strdup("mig_list_cf_names: names_out and cfg must not be NULL");
        return 0;
    }
    rocksdb_options_t *opts = rocksdb_options_create();
    if (opts == NULL) {
        *err = strdup("oom");
        return 0;
    }
    db_apply_opts(opts, cfg);
    size_t count = 0;
    char **names = rocksdb_list_column_families(opts, path, &count, err);
    rocksdb_options_destroy(opts);
    if (*err) {
        return 0;
    }
    *names_out = names;
    return count;
}

void mig_free_cf_names(char **names, size_t count) {
    if (names == NULL) {
        return;
    }
    rocksdb_list_column_families_destroy(names, count);
}

mig_t *mig_open(const char *path, db_opts_t *cfg, const char **names,
                cf_opts_t **cf_opts, size_t cf_count, char **err) {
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
    mig_t *m = calloc(1, sizeof(*m));
    if (!m) {
        *err = strdup("oom");
        return NULL;
    }
    size_t cf_cap = cf_count + 3;
    m->cf_count = cf_count + 1;
    m->cf_cap = cf_cap;
    m->cf_handles = calloc(cf_cap, sizeof *m->cf_handles);
    m->cf_names = calloc(cf_cap, sizeof *m->cf_names);
    m->cf_options = calloc(cf_cap, sizeof *m->cf_options);
    if (!m->cf_handles || !m->cf_names || !m->cf_options) {
        *err = strdup("oom");
        mig_close(m);
        return NULL;
    }
    if (cfg->cache.block_cache_size.has) {
        m->shared_cache =
            rocksdb_cache_create_lru(cfg->cache.block_cache_size.v);
        if (m->shared_cache == NULL) {
            *err = strdup("oom");
            mig_close(m);
            return NULL;
        }
    }
    cf_opts_t default_opts = {.name = "default"};
    m->cf_names[0] = strdup(default_opts.name);
    m->cf_options[0] = cf_create(&default_opts, m->shared_cache);
    for (size_t i = 0; i < cf_count; i++) {
        m->cf_names[i + 1] = strdup(names[i]);
        m->cf_options[i + 1] = cf_create(cf_opts[i], m->shared_cache);
    }
    m->reader = rocksdb_readoptions_create();
    m->writer = rocksdb_writeoptions_create();
    if (!m->reader || !m->writer) {
        *err = strdup("oom");
        mig_close(m);
        return NULL;
    }
    rocksdb_readoptions_set_fill_cache(m->reader, 0);
    rocksdb_readoptions_set_verify_checksums(m->reader, 1);
    rocksdb_readoptions_set_total_order_seek(m->reader, 1);
    m->options = rocksdb_options_create();
    rocksdb_options_set_create_if_missing(m->options, 0);
    rocksdb_options_set_create_missing_column_families(m->options, 0);
    rocksdb_options_set_optimize_manifest_for_recovery(m->options, 0);
    rocksdb_options_set_max_manifest_file_size(m->options, 1);
    rocksdb_options_set_max_manifest_space_amp_pct(m->options, 0);
    db_apply_opts(m->options, cfg);
    m->instance = rocksdb_open_column_families(
        m->options, path, (int)m->cf_count, m->cf_names,
        (const rocksdb_options_t *const *)m->cf_options, m->cf_handles, err);
    if (*err) {
        m->instance = NULL;
        free(m->cf_handles);
        m->cf_handles = NULL;
        mig_close(m);
        return NULL;
    }
    return m;
}

void mig_close(mig_t *m) {
    if (m == NULL) {
        return;
    }
    if (m->cf_handles != NULL) {
        for (size_t i = 0; i < m->cf_count; i++) {
            rocksdb_column_family_handle_destroy(m->cf_handles[i]);
            m->cf_handles[i] = NULL;
        }
        free(m->cf_handles);
        m->cf_handles = NULL;
    }
    if (m->cf_names != NULL) {
        for (size_t i = 0; i < m->cf_count; i++) {
            free((void *)m->cf_names[i]);
            m->cf_names[i] = NULL;
        }
        free(m->cf_names);
        m->cf_names = NULL;
    }
    if (m->cf_options != NULL) {
        for (size_t i = 0; i < m->cf_count; i++) {
            rocksdb_options_destroy(m->cf_options[i]);
            m->cf_options[i] = NULL;
        }
        free(m->cf_options);
        m->cf_options = NULL;
    }
    if (m->reader != NULL) {
        rocksdb_readoptions_destroy(m->reader);
        m->reader = NULL;
    }
    if (m->writer != NULL) {
        rocksdb_writeoptions_destroy(m->writer);
        m->writer = NULL;
    }
    if (m->instance != NULL) {
        rocksdb_close(m->instance);
        m->instance = NULL;
    }
    if (m->options != NULL) {
        rocksdb_options_destroy(m->options);
        m->options = NULL;
    }
    if (m->shared_cache != NULL) {
        rocksdb_cache_destroy(m->shared_cache);
        m->shared_cache = NULL;
    }
    free(m);
}

uint8_t mig_create_cf(mig_t *m, const char *name, cf_opts_t *opts, char **err) {
    if (m == NULL || m->instance == NULL) {
        *err = strdup("mig instance is not open");
        return 0;
    }
    if (name == NULL || opts == NULL) {
        *err = strdup("mig_create_cf: name and opts must not be NULL");
        return 0;
    }
    if (m->cf_count >= 255) {
        *err = strdup("mig_create_cf: too many column families");
        return 0;
    }
    if (m->cf_count >= m->cf_cap) {
        size_t cap = m->cf_cap * 2;
        const char **names = realloc(m->cf_names, cap * sizeof *names);
        if (!names) {
            *err = strdup("oom");
            return 0;
        }
        m->cf_names = names;
        rocksdb_options_t **options =
            realloc(m->cf_options, cap * sizeof *options);
        if (!options) {
            *err = strdup("oom");
            return 0;
        }
        m->cf_options = options;
        rocksdb_column_family_handle_t **handles =
            realloc(m->cf_handles, cap * sizeof *handles);
        if (!handles) {
            *err = strdup("oom");
            return 0;
        }
        m->cf_handles = handles;
        m->cf_cap = cap;
    }
    size_t index = m->cf_count;
    m->cf_options[index] = cf_create(opts, m->shared_cache);
    m->cf_names[index] = strdup(name);
    if (!m->cf_options[index] || !m->cf_names[index]) {
        *err = strdup("oom");
        return 0;
    }
    m->cf_handles[index] = rocksdb_create_column_family(
        m->instance, m->cf_options[index], name, err);
    if (*err) {
        free((void *)m->cf_names[index]);
        m->cf_names[index] = NULL;
        rocksdb_options_destroy(m->cf_options[index]);
        m->cf_options[index] = NULL;
        return 0;
    }
    m->cf_count++;
    return (uint8_t)index;
}

void mig_drop_cf(mig_t *m, uint8_t index, char **err) {
    if (m == NULL || m->instance == NULL) {
        *err = strdup("mig instance is not open");
        return;
    }
    if (index == 0) {
        *err = strdup("invalid cf index: 0 is default, it can't be dropped");
        return;
    }
    if (index >= m->cf_count) {
        *err = strdup("invalid cf index: out of range");
        return;
    }
    rocksdb_drop_column_family(m->instance, m->cf_handles[index], err);
    if (*err) {
        return;
    }
    rocksdb_column_family_handle_destroy(m->cf_handles[index]);
    free((void *)m->cf_names[index]);
    rocksdb_options_destroy(m->cf_options[index]);
    for (size_t i = index; i + 1 < m->cf_count; i++) {
        m->cf_handles[i] = m->cf_handles[i + 1];
        m->cf_names[i] = m->cf_names[i + 1];
        m->cf_options[i] = m->cf_options[i + 1];
    }
    m->cf_count--;
    m->cf_handles[m->cf_count] = NULL;
    m->cf_names[m->cf_count] = NULL;
    m->cf_options[m->cf_count] = NULL;
}

uint64_t mig_copy_chunk(mig_t *m, uint8_t src, uint8_t dst,
                        const char *last_key, size_t last_key_len,
                        uint64_t limit, char **last_key_out,
                        size_t *last_key_out_len, char **err) {
    if (err) {
        *err = NULL;
    }
    if (last_key_out) {
        *last_key_out = NULL;
    }
    if (last_key_out_len) {
        *last_key_out_len = 0;
    }
    if (m == NULL || m->instance == NULL) {
        *err = strdup("mig instance is not open");
        return 0;
    }
    if (src == 0 || dst == 0 || src >= m->cf_count || dst >= m->cf_count ||
        src == dst) {
        *err = strdup("invalid src/dst cf index");
        return 0;
    }
    if (limit == 0) {
        *err = strdup("limit must be positive");
        return 0;
    }
    rocksdb_iterator_t *iter =
        rocksdb_create_iterator_cf(m->instance, m->reader, m->cf_handles[src]);
    if (last_key != NULL && last_key_len > 0) {
        rocksdb_iter_seek(iter, last_key, last_key_len);
        if (rocksdb_iter_valid(iter)) {
            size_t key_len;
            const char *key = rocksdb_iter_key(iter, &key_len);
            if (key_len == last_key_len &&
                memcmp(key, last_key, key_len) == 0) {
                rocksdb_iter_next(iter);
            }
        }
    } else {
        rocksdb_iter_seek_to_first(iter);
    }
    rocksdb_writebatch_t *batch = rocksdb_writebatch_create();
    uint64_t copied = 0;
    char *last_seen = NULL;
    size_t last_seen_len = 0;
    while (rocksdb_iter_valid(iter) && copied < limit) {
        size_t key_len;
        const char *key = rocksdb_iter_key(iter, &key_len);
        size_t value_len;
        const char *value = rocksdb_iter_value(iter, &value_len);
        rocksdb_writebatch_put_cf(batch, m->cf_handles[dst], key, key_len,
                                  value, value_len);
        char *seen = realloc(last_seen, key_len);
        if (!seen) {
            *err = strdup("oom");
            goto clean;
        }
        last_seen = seen;
        memcpy(last_seen, key, key_len);
        last_seen_len = key_len;
        copied++;
        rocksdb_iter_next(iter);
    }
    rocksdb_iter_get_error(iter, err);
    if (*err) {
        goto clean;
    }
    if (last_seen != NULL) {
        *last_key_out = last_seen;
        *last_key_out_len = last_seen_len;
        last_seen = NULL;
    }
    if (copied != 0) {
        rocksdb_write(m->instance, m->writer, batch, err);
    }
clean:
    rocksdb_iter_destroy(iter);
    rocksdb_writebatch_destroy(batch);
    free(last_seen);
    if (*err && *last_key_out) {
        free(*last_key_out);
        *last_key_out = NULL;
        *last_key_out_len = 0;
    }
    if (*err) {
        return 0;
    }
    return copied;
}

void mig_flush_wal(mig_t *m, char **err) {
    if (m == NULL || m->instance == NULL) {
        *err = strdup("mig instance is not open");
        return;
    }
    rocksdb_flush_wal(m->instance, 1, err);
}

void mig_flush_cf(mig_t *m, uint8_t index, char **err) {
    if (m == NULL || m->instance == NULL) {
        *err = strdup("mig instance is not open");
        return;
    }
    if (index == 0 || index >= m->cf_count) {
        *err = strdup("invalid cf index: out of range");
        return;
    }
    rocksdb_flushoptions_t *flush_opts = rocksdb_flushoptions_create();
    if (flush_opts == NULL) {
        *err = strdup("oom");
        return;
    }
    rocksdb_flushoptions_set_wait(flush_opts, 1);
    rocksdb_flush_cf(m->instance, flush_opts, m->cf_handles[index], err);
    rocksdb_flushoptions_destroy(flush_opts);
}
