<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import type { ListOut, ListRow } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import { merged } from '../../meanwhile';
import SaveChanges from '../../parts/SaveChanges.vue';
import { differences, draftOf, keptOf, pick, type RowDraft } from './draft';
import { LABEL, valueOf } from './list';
import { l } from './words';

// The name of a row and its values, one field for each column of the list. More fields go into the
// slot, which gets what the server says about them.
const props = defineProps<{
    list: ListOut;
    /** Left out for a new row. */
    row?: ListRow | undefined;
    /** What was sent from here to make `row` as it is now. */
    sent?: RowDraft | undefined;
    button: string;
    cancel?: string | undefined;
    save: (draft: RowDraft, attempt: Attempt, seen?: ListRow) => Promise<unknown>;
}>();

const LONG = 60;
const columns = props.list.properties;
const start = computed(() => draftOf(props.row ?? { label: '', data: {} }, columns));
const draft = ref(draftOf(start.value, columns)); // a copy, which the fields write in
const dirty = computed(() => snapshot(draft.value) !== snapshot(start.value));
/** The row as it was when somebody began to type. What others change after that is told when they save. */
let seen = props.row;
// When the row is read again, what was typed since it was sent, or shown, stays and is not saved yet.
watch(start, (now, before) => {
    const { sent, row } = props;
    const old = sent ? keptOf(sent) : seen!;
    draft.value = draftOf(merged(sent ?? before, draft.value, now), columns);
    // In a column that somebody else has changed too, what was typed must not go before a question. The
    // rest is seen as it is now: what is saved already must not count as a change once more.
    const asks = differences(columns, draft.value, now).filter((c) => valueOf(old, c) !== valueOf(now, c));
    if (!asks.length) seen = row;
    else {
        const { [LABEL]: label = now.label, ...data } = pick(old, asks);
        seen = { ...row!, version: seen!.version, label, data: { ...now.data, ...data } };
    }
});

/** What is on its way to the server. */
let going = '';
const form = useSubmit(
    ['label', 'owner', ...columns.map((c) => `data.${c}`)],
    (attempt) => {
        going = snapshot(draft.value);
        return props.save(draft.value, attempt, seen);
    },
    () => ({ label: draft.value.label.trim() ? undefined : l('name_empty') }),
);
// Saving a new row opens its page.
useUnsaved(() => dirty.value && !(form.busy && (!props.row || snapshot(draft.value) === going)));
</script>

<template>
    <form class="c-form" novalidate :inert="form.busy && !row" @submit.prevent="form.submit">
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
            <SaveChanges :label="button" :fresh="!row" :dirty="dirty" :busy="form.busy" />
            <Button v-if="cancel" kind="text" :to="cancel">{{ common('cancel') }}</Button>
        </div>
    </form>
</template>
