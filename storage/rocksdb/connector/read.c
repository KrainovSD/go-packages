// Copyright 2026 KrainovSD
#include "read.h"
#include "arena.h"
#include "db.h"
#include "rocksdb_vendor/c.h"
#include <endian.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

void db_read(db_t *db, uint8_t cf_index, uint8_t reader_index,
             const rocksdb_snapshot_t *snapshot, const char *key,
             size_t key_len, size_t *value_len, db_arena_t *arena, char **err) {
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    db_cf_is_valid(db, cf_index, err);
    if (*err) {
        return;
    }
    db_reader_is_valid(db, reader_index, err);
    if (*err) {
        return;
    }
    db_arena_is_valid(arena, err);
    if (*err) {
        return;
    }
    db_arena_reset(arena, err);
    if (*err) {
        return;
    }
    rocksdb_readoptions_t *reader =
        db_read_options_acquire(db, reader_index, snapshot, err);
    if (*err) {
        return;
    }
    rocksdb_pinnable_handle_t *h = rocksdb_get_pinned_cf_v2(
        db->instance, reader, db->cf_handles[cf_index], key, key_len, err);
    db_read_options_release(db, reader_index, reader, snapshot);
    if (*err) {
        return;
    }
    if (!h) {
        return;
    }
    const char *inner = rocksdb_pinnable_handle_get_value(h, value_len);
    if (*value_len == 0) {
        rocksdb_pinnable_handle_destroy(h);
        return;
    }
    db_arena_append(arena, (char *)inner, *value_len, err);
    rocksdb_pinnable_handle_destroy(h);
    return;
}

static bool key_in_prefix(const char *key, size_t key_len, const char *target,
                          size_t target_len, size_t prefix_len,
                          size_t prefix_offset) {
    if (key_len < prefix_offset + prefix_len ||
        target_len < prefix_offset + prefix_len) {
        return false;
    }
    return memcmp(key + prefix_offset, target + prefix_offset, prefix_len) == 0;
}

static int cf_key_cmp(uint8_t type, const char *a, size_t a_len, const char *b,
                      size_t b_len) {
    if (type == CF_COMPARATOR_U64_LE && a_len == sizeof(uint64_t) &&
        b_len == sizeof(uint64_t)) {
        uint64_t x = le64toh(*(const uint64_t *)a);
        uint64_t y = le64toh(*(const uint64_t *)b);
        return x < y ? -1 : x > y ? 1 : 0;
    }
    size_t n = a_len < b_len ? a_len : b_len;
    int c = memcmp(a, b, n);
    if (c != 0) {
        return c;
    }
    return a_len < b_len ? -1 : a_len > b_len ? 1 : 0;
}

void db_read_all(db_t *db, db_read_all_opts *opts, db_arena_t *arena,
                 char **err) {
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    db_cf_is_valid(db, opts->cf_index, err);
    if (*err) {
        return;
    }
    db_reader_is_valid(db, opts->reader_index, err);
    if (*err) {
        return;
    }
    db_arena_is_valid(arena, err);
    if (*err) {
        return;
    }
    db_arena_reset(arena, err);
    if (*err) {
        return;
    }
    rocksdb_readoptions_t *reader =
        db_read_options_acquire(db, opts->reader_index, opts->snapshot, err);
    if (*err) {
        return;
    }
    rocksdb_column_family_handle_t *cf_handle = db->cf_handles[opts->cf_index];
    uint8_t prefix_reader =
        rocksdb_readoptions_get_prefix_same_as_start(reader);
    bool with_prefix = opts->prefix != NULL && opts->prefix_len > 0;
    bool seek_by_prefix_bloom =
        rocksdb_readoptions_get_total_order_seek(reader) == 0 &&
        db->cf_prefix_lens[opts->cf_index] > 0;
    bool can_seek = with_prefix || !seek_by_prefix_bloom;
    rocksdb_iterator_t *iter =
        rocksdb_create_iterator_cf(db->instance, reader, cf_handle);
    if (!iter) {
        db_read_options_release(db, opts->reader_index, reader, opts->snapshot);
        *err = strdup("create iterator");
        return;
    }
    uint64_t offset = opts->offset;
    char *cursor = opts->cursor;
    size_t cursor_len = opts->cursor_len;
    bool with_cursor = cursor != NULL && cursor_len > 0;
    bool keys = opts->keys;
    uint64_t limit = opts->limit;
    char *seek_target = opts->prefix;
    size_t seek_target_len = opts->prefix_len;
    if (cursor != NULL && cursor_len > 0) {
        seek_target = cursor;
        seek_target_len = cursor_len;
    }
    if (can_seek) {
        if (seek_target != NULL && seek_target_len > 0) {
            if (opts->reverse) {
                rocksdb_iter_seek_for_prev(iter, seek_target, seek_target_len);
            } else {
                rocksdb_iter_seek(iter, seek_target, seek_target_len);
            }
        } else {
            if (opts->reverse) {
                rocksdb_iter_seek_to_last(iter);
            } else {
                rocksdb_iter_seek_to_first(iter);
            }
        }
        if (with_cursor) {
            size_t key_len;
            const char *key = NULL;
            if (rocksdb_iter_valid(iter)) {
                key = rocksdb_iter_key(iter, &key_len);
            }
            if (key == NULL || key_len != cursor_len ||
                memcmp(key, cursor, key_len) != 0) {
                rocksdb_iter_get_error(iter, err);
                if (*err == NULL) {
                    *err = strdup("cursor key not found");
                }
                rocksdb_iter_destroy(iter);
                db_read_options_release(db, opts->reader_index, reader, opts->snapshot);
                return;
            }
            if (opts->reverse) {
                rocksdb_iter_prev(iter);
            } else {
                rocksdb_iter_next(iter);
            }
        }
    } else {
        if (opts->reverse) {
            rocksdb_iter_seek_to_last(iter);
        } else {
            rocksdb_iter_seek_to_first(iter);
        }
        if (seek_target != NULL && seek_target_len > 0) {
            bool cursor_found = false;
            while (rocksdb_iter_valid(iter)) {
                size_t key_len;
                const char *key = rocksdb_iter_key(iter, &key_len);
                if (with_cursor) {
                    if (key_len == cursor_len &&
                        memcmp(key, cursor, cursor_len) == 0) {
                        cursor_found = true;
                        if (opts->reverse) {
                            rocksdb_iter_prev(iter);
                        } else {
                            rocksdb_iter_next(iter);
                        }
                        break;
                    }
                } else {
                    int c = cf_key_cmp(db->cf_comparators[opts->cf_index], key,
                                       key_len, seek_target, seek_target_len);
                    if ((opts->reverse && c <= 0) ||
                        (!opts->reverse && c >= 0)) {
                        break;
                    }
                }
                if (opts->reverse) {
                    rocksdb_iter_prev(iter);
                } else {
                    rocksdb_iter_next(iter);
                }
            }
            if (with_cursor && !cursor_found) {
                rocksdb_iter_get_error(iter, err);
                if (*err == NULL) {
                    *err = strdup("cursor key not found");
                }
                rocksdb_iter_destroy(iter);
                db_read_options_release(db, opts->reader_index, reader, opts->snapshot);
                return;
            }
        }
    }
    bool with_window =
        with_prefix && !prefix_reader &&
        opts->prefix_len >= db->cf_prefix_offsets[opts->cf_index] +
                                db->cf_prefix_lens[opts->cf_index];
    while (rocksdb_iter_valid(iter)) {
        if (with_window) {
            size_t key_len;
            const char *key = rocksdb_iter_key(iter, &key_len);
            if (!key_in_prefix(key, key_len, opts->prefix, opts->prefix_len,
                               db->cf_prefix_lens[opts->cf_index],
                               db->cf_prefix_offsets[opts->cf_index])) {
                break;
            }
        }
        if (offset > 0) {
            offset--;
            goto NEXT_ITERATION;
        }
        if (keys) {
            size_t key_len;
            const char *key = rocksdb_iter_key(iter, &key_len);
            db_arena_append(arena, (char *)key, key_len, err);
        }
        size_t value_len;
        const char *value = rocksdb_iter_value(iter, &value_len);
        db_arena_append(arena, (char *)value, value_len, err);
        if (*err) {
            rocksdb_iter_destroy(iter);
            db_read_options_release(db, opts->reader_index, reader, opts->snapshot);
            return;
        }
        limit--;
        if (limit == 0) {
            break;
        }

    NEXT_ITERATION:
        if (!opts->reverse) {
            rocksdb_iter_next(iter);
        } else {
            rocksdb_iter_prev(iter);
        }
    }
    rocksdb_iter_get_error(iter, err);
    rocksdb_iter_destroy(iter);
    db_read_options_release(db, opts->reader_index, reader, opts->snapshot);
}

void db_read_batch_single_cf(db_t *db, uint8_t cf_index, uint8_t reader_index,
                             const rocksdb_snapshot_t *snapshot,
                             const rocksdb_slice_t *keys, size_t keys_count,
                             bool sorted_keys, db_arena_t *arena, char **err) {
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    db_cf_is_valid(db, cf_index, err);
    if (*err) {
        return;
    }
    db_reader_is_valid(db, reader_index, err);
    if (*err) {
        return;
    }
    db_arena_is_valid(arena, err);
    if (*err) {
        return;
    }
    db_arena_reset(arena, err);
    if (*err) {
        return;
    }
    rocksdb_readoptions_t *reader =
        db_read_options_acquire(db, reader_index, snapshot, err);
    if (*err) {
        return;
    }
    rocksdb_pinnable_multi_get_t *mg = rocksdb_batched_multi_get_pinned_cf(
        db->instance, reader, db->cf_handles[cf_index], keys_count, keys,
        sorted_keys);
    db_read_options_release(db, reader_index, reader, snapshot);
    for (size_t i = 0; i < rocksdb_pinnable_multi_get_count(mg); i++) {
        const char *value;
        size_t value_len;
        const char *error;
        size_t error_len;

        int res = rocksdb_pinnable_multi_get_result(mg, i, &value, &value_len,
                                                    &error, &error_len);
        if (res == rocksdb_pinnable_multi_get_error) {
            *err = malloc(error_len + 1);
            if (*err != NULL) {
                memcpy(*err, error, error_len);
                (*err)[error_len] = '\0';
            }
            goto cleanup;
        }
        if (res == rocksdb_pinnable_multi_get_not_found) {
            value_len = 0;
            value = NULL;
        }
        db_arena_append(arena, (char *)value, value_len, err);
        if (*err) {
            goto cleanup;
        }
    }
cleanup:
    if (mg) {
        rocksdb_pinnable_multi_get_destroy(mg);
    }
}

void db_read_batch_multi_cf(db_t *db, uint8_t *cf_indexes, uint8_t reader_index,
                            const rocksdb_snapshot_t *snapshot,
                            const char **keys, size_t *key_lens,
                            size_t keys_count, db_arena_t *arena, char **err) {
    db_is_valid(db, err);
    if (*err) {
        return;
    }
    db_reader_is_valid(db, reader_index, err);
    if (*err) {
        return;
    }
    db_arena_is_valid(arena, err);
    if (*err) {
        return;
    }
    db_arena_reset(arena, err);
    if (*err) {
        return;
    }
    rocksdb_readoptions_t *reader =
        db_read_options_acquire(db, reader_index, snapshot, err);
    if (*err) {
        return;
    }
    char **values = (char **)malloc(keys_count * sizeof(*values));
    size_t *value_lens = (size_t *)malloc(keys_count * sizeof(*value_lens));
    char **errs = (char **)malloc(keys_count * sizeof(*values));
    const rocksdb_column_family_handle_t **cf_handles =
        (const rocksdb_column_family_handle_t **)malloc(keys_count *
                                                        sizeof(*cf_handles));
    if (!values || !value_lens || !errs || !cf_handles) {
        *err = strdup("oom");
        goto cleanup;
    }
    for (size_t i = 0; i < keys_count; i++) {
        values[i] = NULL;
        value_lens[i] = 0;
        errs[i] = NULL;
        db_cf_is_valid(db, cf_indexes[i], err);
        if (*err) {
            goto cleanup;
        }
        cf_handles[i] = db->cf_handles[cf_indexes[i]];
    }
    rocksdb_multi_get_cf(db->instance, reader, cf_handles, keys_count, keys,
                         key_lens, values, value_lens, errs);
    for (size_t i = 0; i < keys_count; i++) {
        if (errs[i] != NULL) {
            *err = strdup(errs[i]);
            goto cleanup;
        }
        size_t value_len = (size_t)value_lens[i];
        char *value = values[i];
        if (value == NULL) {
            value_len = 0;
        }
        db_arena_append(arena, value, value_len, err);
        if (*err) {
            goto cleanup;
        }
    }
cleanup:
    db_read_options_release(db, reader_index, reader, snapshot);
    if (values) {
        for (size_t i = 0; i < keys_count; i++) {
            if (values[i] != NULL) {
                free(values[i]);
                values[i] = NULL;
            }
        }
        free(values);
    }
    if (value_lens) {
        free(value_lens);
    }
    if (cf_handles) {
        free(cf_handles);
    }
    if (errs) {
        size_t total_len = 0;
        for (size_t i = 0; i < keys_count; i++) {
            if (errs[i] != NULL) {
                total_len += strlen(errs[i]) + 1;
            }
        }
        if (total_len > 0) {
            *err = malloc(total_len + 1);
        }
        size_t offset = 0;
        for (size_t i = 0; i < keys_count; i++) {
            if (errs[i] != NULL) {
                if (*err != NULL) {
                    int written = snprintf(
                        *err + offset, total_len + 1 - offset, "%s\n", errs[i]);
                    if (written > 0) {
                        offset += (size_t)written;
                    }
                }
                free(errs[i]);
                errs[i] = NULL;
            }
        }
        free(errs);
    }
}
