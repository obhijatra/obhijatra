<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { ListHeld } from '@/lib/api/types.gen';
import { common, errorText, formatDateTime, formatRelative } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { confirm } from '@/ui/dialogs';
import { iconSchedule, iconWarning } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit } from '../../form';
import { useProject } from '../../project';
import { LABEL, columnName, valueOf } from './list';
import ValueList from './ValueList.vue';
import { l } from './words';

// A change from a record that waits: what it would do to the list, why it waits, and the two ways to
// end that.
const props = defineProps<{ list: string; held: ListHeld }>();
const emit = defineEmits<{ done: [] }>();
const { can, at } = useProject();
const heading = useId();

const name = computed(() => props.held.row_label || props.held.label || l('held_new'));
const known = computed(() => props.held.row_label !== '');
const path = { list: props.list, held: props.held.id };

/** The row as it is now, to put the change beside it. */
const row = useAsync((signal) =>
    known.value
        ? call('GET /api/v1/lists/{list}/rows/{row}', {
              path: { list: props.list, row: props.held.row },
              signal,
              background: true,
          })
        : Promise.resolve(undefined),
);
const gone = computed(() => !!row.data?.deleted_at);
const values = computed(() => {
    const all = { ...(props.held.label ? { [LABEL]: props.held.label } : {}), ...props.held.data };
    const now = (column: string) => (row.data ? valueOf(row.data, column) : '');
    return Object.entries(all)
        .filter(([column, value]) => !row.data || value !== now(column))
        .map(([column, value]) => {
            const [before, after] = [now(column), value || l('blank')];
            return { name: columnName(column), text: before ? l('was_becomes', { before, after }) : after };
        });
});
const why = computed(() =>
    l(
        (
            {
                create: 'held_create',
                earlier: 'held_earlier',
                approval: 'held_approval',
                deleted: 'held_deleted',
                exists: 'held_exists',
                large: 'held_large',
            } as const
        )[props.held.reason] ?? 'held_create',
    ),
);

const failure = ref<string>();
const busy = ref(false);
const naming = ref(false);
const label = ref('');

/** Somebody else may have dealt with it while the page was open. */
function over(e: unknown): boolean {
    if (!(e instanceof ApiError) || e.code !== 'not_found') return false;
    showSnack(l('held_gone'));
    emit('done');
    return true;
}

async function apply(called = '') {
    try {
        await call('POST /api/v1/lists/{list}/held/{held}/apply', { path, body: { label: called } });
    } catch (e) {
        if (!over(e)) throw e;
        return;
    }
    showSnack(l('held_applied'));
    emit('done');
}

async function carryOut() {
    failure.value = undefined;
    if (!known.value && !props.held.label) {
        naming.value = true;
        return;
    }
    busy.value = true;
    try {
        await apply();
    } catch (e) {
        failure.value = errorText(e);
    } finally {
        busy.value = false;
    }
}
const form = useSubmit(
    ['label'],
    async () => {
        await apply(label.value);
        naming.value = false;
    },
    () => ({ label: label.value.trim() ? undefined : l('name_empty') }),
);

async function drop() {
    const done = await confirm({
        title: l('held_drop_title'),
        text: l('held_drop_text', { name: props.held.by_name || l('somebody') }),
        confirm: l('held_drop'),
        danger: true,
        work: async () => {
            try {
                await call('DELETE /api/v1/lists/{list}/held/{held}', { path });
            } catch (e) {
                if (!over(e)) throw e;
            }
        },
    });
    if (!done) return;
    showSnack(l('held_dropped'));
    emit('done');
}
</script>

<template>
    <article class="c-held" :aria-labelledby="heading">
        <header class="c-held-head">
            <h3 :id="heading" class="ui-title-s">{{ name }}</h3>
            <StatusChip v-if="held.problem" tone="warning" :icon="iconWarning">{{
                l('held_due')
            }}</StatusChip>
            <StatusChip v-else :icon="iconSchedule">
                {{
                    held.expires_at
                        ? l('held_waits', { when: formatDateTime(held.expires_at) })
                        : l('held_waits_open')
                }}
            </StatusChip>
        </header>
        <p class="ui-caption ui-muted">
            {{
                l('held_by', {
                    name: held.by_name || l('somebody'),
                    when: formatRelative(held.held_at),
                })
            }}
            <template v-if="held.submission && can('submission.read')">
                · <Anchor :to="at('data', 'record', held.submission)">{{ l('record_open') }}</Anchor>
            </template>
        </p>
        <p class="ui-prose">{{ why }}</p>
        <ValueList v-if="values.length" :values="values" />
        <Banner v-if="failure" tone="error">{{ failure }}</Banner>
        <div v-if="can('list.edit')" class="ui-cluster">
            <Button v-if="gone" :to="at('lists', list, 'rows', held.row)">{{ l('held_row_open') }}</Button>
            <Button v-else :kind="held.problem ? 'filled' : 'outlined'" :busy="busy" @click="carryOut">
                {{ l(known ? 'held_apply' : 'held_apply_new') }}
            </Button>
            <Button kind="danger-text" :disabled="busy" @click="drop">{{ l('held_drop') }}</Button>
        </div>
        <Dialog v-model:open="naming" size="s" :title="l('held_name_title')" :firm="form.busy">
            <form :id="`${heading}-name`" class="ui-stack-l" novalidate @submit.prevent="form.submit">
                <p>{{ l('held_name_text') }}</p>
                <TextField v-model="label" autofocus :label="l('row_name')" :error="form.errors['label']" />
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            </form>
            <template #actions="{ close }">
                <Button kind="text" @click="close">{{ common('cancel') }}</Button>
                <Button kind="filled" type="submit" :form="`${heading}-name`" :busy="form.busy">
                    {{ l('held_apply_new') }}
                </Button>
            </template>
        </Dialog>
    </article>
</template>

<style>
.c-held {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-24);
    border-block-end: 1px solid var(--kds-color-divider);
}

.c-held-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-16);
}
</style>
