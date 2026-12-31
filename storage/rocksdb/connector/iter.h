// Copyright 2026 KrainovSD
#ifndef STORAGE_ROCKSDB_CONNECTOR_ITER_H_
#define STORAGE_ROCKSDB_CONNECTOR_ITER_H_
#include "db.h"
#include "rocksdb_vendor/c.h"

typedef struct {
    db_t *db;
    rocksdb_iterator_t *iter;
    rocksdb_readoptions_t *reader;
    uint8_t reader_index;
    const rocksdb_snapshot_t *snapshot;
} db_iterator_t;

db_iterator_t *db_iterator_create(db_t *db, uint8_t cf_index,
                                  uint8_t reader_index,
                                  const rocksdb_snapshot_t *snapshot,
                                  char **err);

void db_iterator_destroy(db_iterator_t *it);

unsigned char db_iterator_valid(const db_iterator_t *it);

void db_iterator_current(const db_iterator_t *it, const char **key,
                         size_t *key_len, const char **value,
                         size_t *value_len, unsigned char *valid);

void db_iterator_next(db_iterator_t *it, const char **key, size_t *key_len,
                      const char **value, size_t *value_len,
                      unsigned char *valid);

void db_iterator_prev(db_iterator_t *it, const char **key, size_t *key_len,
                      const char **value, size_t *value_len,
                      unsigned char *valid);

void db_iterator_seek_to_first(db_iterator_t *it, const char **key,
                               size_t *key_len, const char **value,
                               size_t *value_len, unsigned char *valid);

void db_iterator_seek_to_last(db_iterator_t *it, const char **key,
                              size_t *key_len, const char **value,
                              size_t *value_len, unsigned char *valid);

void db_iterator_seek(db_iterator_t *it, const char *target,
                      size_t target_len, const char **key, size_t *key_len,
                      const char **value, size_t *value_len,
                      unsigned char *valid);

void db_iterator_seek_for_prev(db_iterator_t *it, const char *target,
                               size_t target_len, const char **key,
                               size_t *key_len, const char **value,
                               size_t *value_len, unsigned char *valid);

void db_iterator_get_error(const db_iterator_t *it, char **err);

#endif // STORAGE_ROCKSDB_CONNECTOR_ITER_H_
