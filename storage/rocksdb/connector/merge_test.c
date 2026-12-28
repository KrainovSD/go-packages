// Copyright 2026 KrainovSD
#include "merge_test.h"
#include <stdlib.h>
#include <string.h>

#define CF_CONCAT_MERGE_NAME "cf_concat_merge_v1"
#define CF_CONCAT_SEPARATOR '|'

static void concat_destructor(void *state) { free(state); }

static char *concat_join(const char *existing_value,
                         size_t existing_value_length,
                         const char *const *operands_list,
                         const size_t *operands_list_length, int num_operands,
                         size_t *new_value_length) {
    size_t total = 0;
    if (existing_value != NULL) {
        total += existing_value_length + 1;
    }
    for (int i = 0; i < num_operands; i++) {
        total += operands_list_length[i] + 1;
    }
    char *out = malloc(total > 0 ? total : 1);
    if (out == NULL) {
        return NULL;
    }
    size_t pos = 0;
    if (existing_value != NULL) {
        memcpy(out + pos, existing_value, existing_value_length);
        pos += existing_value_length;
        out[pos++] = CF_CONCAT_SEPARATOR;
    }
    for (int i = 0; i < num_operands; i++) {
        memcpy(out + pos, operands_list[i], operands_list_length[i]);
        pos += operands_list_length[i];
        if (i + 1 < num_operands) {
            out[pos++] = CF_CONCAT_SEPARATOR;
        }
    }
    *new_value_length = pos;
    return out;
}

static char *concat_full_merge(void *state, const char *key, size_t key_length,
                               const char *existing_value,
                               size_t existing_value_length,
                               const char *const *operands_list,
                               const size_t *operands_list_length,
                               int num_operands, unsigned char *success,
                               size_t *new_value_length) {
    (void)state;
    (void)key;
    (void)key_length;
    char *out =
        concat_join(existing_value, existing_value_length, operands_list,
                    operands_list_length, num_operands, new_value_length);
    *success = out != NULL;
    return out;
}

static char *concat_partial_merge(void *state, const char *key,
                                  size_t key_length,
                                  const char *const *operands_list,
                                  const size_t *operands_list_length,
                                  int num_operands, unsigned char *success,
                                  size_t *new_value_length) {
    (void)state;
    (void)key;
    (void)key_length;
    char *out = concat_join(NULL, 0, operands_list, operands_list_length,
                            num_operands, new_value_length);
    *success = out != NULL;
    return out;
}

static const char *concat_name(void *state) {
    (void)state;
    return CF_CONCAT_MERGE_NAME;
}

rocksdb_mergeoperator_t *cf_concat_merge_create(void) {
    return rocksdb_mergeoperator_create(
        NULL, &concat_destructor, &concat_full_merge, &concat_partial_merge,
        NULL, &concat_name);
}
