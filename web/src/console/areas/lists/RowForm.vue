<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { ListOut, ListRow } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import { draftOf, type RowDraft } from './draft';
import { l } from './words';

// The name of a row and its values, one field for each column of the list. More fields go into the
// slot, which gets what the server says about them.
const props = defineProps<{
    list: ListOut;
    /** Left out for a new row. */
    row?: ListRow | undefined;
    button: string;
    cancel?: string | undefined;
    save: (draft: RowDraft) => Promise<unknown>;
}>();

const LONG = 60;
const columns = props.list.properties;
const start = () => draftOf(props.row ?? { label: '', data: {} }, columns);
const draft = ref(start());
const saved = ref(snapshot(draft.value));
const dirty = computed(() => snapshot(draft.value) !== saved.value);
watch(
    () => props.row,
    () => {
        draft.value = start();
        saved.value = snapshot(draft.value);
    },
);

const form = useSubmit(
    ['label', 'owner', ...columns.map((c) => `data.${c}`)],
    () => props.save(draft.value),
    () => ({ label: draft.value.label.trim() ? undefined : l('name_empty') }),
);
useUnsaved(() => dirty.value && !form.busy);
</script>

<template>
    <form class="c-form" novalidate @submit.prevent="form.submit">
        <TextField v-model="draft.label" :label="l('row_name')" :error="form.errors['label']" />
        <component
            :is="(row?.data[c] ?? '').length > LONG ? TextArea : TextField"
            v-for="c in columns"
            :key="c"
            :model-value="draft.data[c] ?? ''"
            :label="c"
            :error="form.errors[`data.${c}`]"
            @update:model-value="(v: string) => (draft.data[c] = v)"
        />
        <p v-if="!columns.length" class="ui-muted">{{ l('no_columns') }}</p>
        <slot :errors="form.errors" />
        <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        <div class="c-form-actions">
            <Button
                :kind="row ? 'outlined' : 'filled'"
                type="submit"
                :busy="form.busy"
                :disabled="row && !dirty"
            >
                {{ button }}
            </Button>
            <Button v-if="cancel" kind="text" :to="cancel">{{ common('cancel') }}</Button>
        </div>
    </form>
</template>
