// Copyright 2026 KrainovSD
#include "iter.h"
#include <stdlib.h>
#include <string.h>

static void db_iterator_read(const db_iterator_t *it, const char **key,
                             size_t *key_len, const char **value,
                             size_t *value_len, unsigned char *valid) {
    *key = NULL;
    *key_len = 0;
    *value = NULL;
    *value_len = 0;
    *valid = 0;
    if (!it || !rocksdb_iter_valid(it->iter)) {
        return;
    }
    *valid = 1;
    *key = rocksdb_iter_key(it->iter, key_len);
    *value = rocksdb_iter_value(it->iter, value_len);
}

db_iterator_t *db_iterator_create(db_t *db, uint8_t cf_index,
                                  uint8_t reader_index,
                                  const rocksdb_snapshot_t *snapshot,
                                  char **err) {
    db_is_valid(db, err);
    if (*err) {
        return NULL;
    }
    db_cf_is_valid(db, cf_index, err);
    if (*err) {
        return NULL;
    }
    db_reader_is_valid(db, reader_index, err);
    if (*err) {
        return NULL;
    }
    rocksdb_readoptions_t *reader =
        db_read_options_acquire(db, reader_index, snapshot, err);
    if (*err) {
        return NULL;
    }
    db_iterator_t *it = malloc(sizeof(*it));
    if (!it) {
        db_read_options_release(db, reader_index, reader, snapshot);
        *err = strdup("oom");
        return NULL;
    }
    it->iter = rocksdb_create_iterator_cf(db->instance, reader,
                                          db->cf_handles[cf_index]);
    if (!it->iter) {
        db_read_options_release(db, reader_index, reader, snapshot);
        free(it);
        *err = strdup("create iterator");
        return NULL;
    }
    it->db = db;
    it->reader = reader;
    it->reader_index = reader_index;
    it->snapshot = snapshot;
    return it;
}

void db_iterator_destroy(db_iterator_t *it) {
    if (!it) {
        return;
    }
    rocksdb_iter_destroy(it->iter);
    db_read_options_release(it->db, it->reader_index, it->reader, it->snapshot);
    free(it);
}

unsigned char db_iterator_valid(const db_iterator_t *it) {
    if (!it) {
        return 0;
    }
    return rocksdb_iter_valid(it->iter);
}

void db_iterator_current(const db_iterator_t *it, const char **key,
                         size_t *key_len, const char **value, size_t *value_len,
                         unsigned char *valid) {
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_next(db_iterator_t *it, const char **key, size_t *key_len,
                      const char **value, size_t *value_len,
                      unsigned char *valid) {
    if (!it) {
        return;
    }
    rocksdb_iter_next(it->iter);
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_prev(db_iterator_t *it, const char **key, size_t *key_len,
                      const char **value, size_t *value_len,
                      unsigned char *valid) {
    if (!it) {
        return;
    }
    rocksdb_iter_prev(it->iter);
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_seek_to_first(db_iterator_t *it, const char **key,
                               size_t *key_len, const char **value,
                               size_t *value_len, unsigned char *valid) {
    if (!it) {
        return;
    }
    rocksdb_iter_seek_to_first(it->iter);
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_seek_to_last(db_iterator_t *it, const char **key,
                              size_t *key_len, const char **value,
                              size_t *value_len, unsigned char *valid) {
    if (!it) {
        return;
    }
    rocksdb_iter_seek_to_last(it->iter);
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_seek(db_iterator_t *it, const char *target, size_t target_len,
                      const char **key, size_t *key_len, const char **value,
                      size_t *value_len, unsigned char *valid) {
    if (!it) {
        return;
    }
    rocksdb_iter_seek(it->iter, target, target_len);
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_seek_for_prev(db_iterator_t *it, const char *target,
                               size_t target_len, const char **key,
                               size_t *key_len, const char **value,
                               size_t *value_len, unsigned char *valid) {
    if (!it) {
        return;
    }
    rocksdb_iter_seek_for_prev(it->iter, target, target_len);
    db_iterator_read(it, key, key_len, value, value_len, valid);
}

void db_iterator_get_error(const db_iterator_t *it, char **err) {
    if (!it) {
        return;
    }
    rocksdb_iter_get_error(it->iter, err);
}
