// Copyright 2026 KrainovSD
#ifndef STORAGE_ROCKSDB_CONNECTOR_MIGRATE_H_
#define STORAGE_ROCKSDB_CONNECTOR_MIGRATE_H_
#include "cf.h"
#include "db.h"
#include "rocksdb_vendor/c.h"
#include <stddef.h>

typedef struct {
    rocksdb_t *instance;
    rocksdb_options_t *options;
    const char **cf_names;
    rocksdb_options_t **cf_options;
    rocksdb_column_family_handle_t **cf_handles;
    size_t cf_count, cf_cap;
    rocksdb_readoptions_t *reader;
    rocksdb_writeoptions_t *writer;
    rocksdb_cache_t *shared_cache;
} mig_t;

size_t mig_list_cf_names(const char *path, db_opts_t *cfg, char ***names_out,
                         char **err);
void mig_free_cf_names(char **names, size_t count);

mig_t *mig_open(const char *path, db_opts_t *cfg, const char **names,
                cf_opts_t **cf_opts, size_t cf_count, char **err);

void mig_close(mig_t *m);

uint8_t mig_create_cf(mig_t *m, const char *name, cf_opts_t *opts, char **err);

void mig_drop_cf(mig_t *m, uint8_t index, char **err);

uint64_t mig_copy_chunk(mig_t *m, uint8_t src, uint8_t dst,
                        const char *last_key, size_t last_key_len,
                        uint64_t limit, char **last_key_out,
                        size_t *last_key_out_len, char **err);

void mig_flush_wal(mig_t *m, char **err);

void mig_flush_cf(mig_t *m, uint8_t index, char **err);

#endif // STORAGE_ROCKSDB_CONNECTOR_MIGRATE_H_
