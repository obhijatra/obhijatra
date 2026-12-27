<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue';
import { useRoute } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import type { ListRow, ListRowStep } from '@/lib/api/types.gen';
import { errorText, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconPersonAdd } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useAttempt } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { person } from '../../session';
import { useTitle } from '../../title';
import { changeOf, type Clash, differences, type RowDraft } from './draft';
import GiveRows from './GiveRows.vue';
import { columnName, useList, useTeam, valueOf } from './list';
import Meanwhile from './Meanwhile.vue';
import RowForm from './RowForm.vue';
import RowHistory from './RowHistory.vue';
import SettleRow from './SettleRow.vue';
import ValueList from './ValueList.vue';
import { l } from './words';

const { can, at, above } = useProject();
const { id, list } = useList();
const path = { list: id, row: useRoute().params['row'] as string };
const team = useTeam();

const fetchRow = (signal?: AbortSignal) =>
    call('GET /api/v1/lists/{list}/rows/{row}', { path, ...(signal ? { signal } : {}) });
const fetchSteps = (before?: number, signal?: AbortSignal) =>
    call('GET /api/v1/lists/{list}/rows/{row}/history', {
        path,
        query: { before },
        ...(signal ? { signal } : {}),
    });

/** What was in the form when it was sent, once that is saved. */
let sent: RowDraft | undefined;
const found = useAsync(async (signal) => {
    const [row, history] = await Promise.all([fetchRow(signal), fetchSteps(undefined, signal)]);
    // What people disagree about may lie further back than the first page.
    while (row.conflict && history.more && history.steps.every((s) => s.conflict)) {
        const older = await fetchSteps(history.steps.at(-1)!.version, signal);
        history.steps.push(...older.steps);
        history.more = older.more;
    }
    const from = sent;
    sent = undefined;
    return { row, sent: from, ...history };
});
const row = computed(() => found.data?.row);
useTitle(() => row.value?.label ?? l('row'));
const may = computed(() => can('list.edit') && !row.value?.deleted_at);

const older = ref(false);
async function showOlder() {
    const now = found.data!;
    older.value = true;
    try {
        const { steps, more } = await fetchSteps(now.steps.at(-1)!.version);
        found.set({ ...now, steps: [...now.steps, ...steps], more });
    } catch (e) {
        showSnack(errorText(e));
    } finally {
        older.value = false;
    }
}

/** Two people had the row open. The second one sees here what the first one saved. */
const met = shallowRef<{
    name: string;
    clashes: Clash[];
    save(chosen: Record<string, string>): Promise<void>;
}>();

const pick = (from: Pick<ListRow, 'label' | 'data'>, columns: readonly string[]) =>
    Object.fromEntries(columns.map((c) => [c, valueOf(from, c)]));

const save = ({ label, data }: RowDraft, _: unknown, seen = row.value!) => {
    const typed = { label, data: { ...data } };
    return store(typed, seen, typed);
};

/** Saves what somebody typed, or `draft` instead of it, in a row that looked like `seen`. */
async function store(typed: RowDraft, seen: ListRow, draft: RowDraft, done = l('row_saved')): Promise<void> {
    const columns = list.data!.properties;
    const mine = differences(columns, seen, draft);
    try {
        await call('PATCH /api/v1/lists/{list}/rows/{row}', {
            path,
            body: changeOf(seen.version, pick(draft, mine)),
        });
    } catch (e) {
        if (e instanceof ApiError && e.code === 'row_changed') return meet(typed, seen, draft, mine);
        throw e;
    }
    met.value = undefined;
    sent = typed;
    await found.run();
    showSnack(done);
}

async function meet(typed: RowDraft, seen: ListRow, draft: RowDraft, mine: string[]): Promise<void> {
    const [now, { steps }] = await Promise.all([fetchRow(), fetchSteps()]);
    const since = steps.filter((s) => s.version > seen.version);
    // After a lost answer it can be the person's own try that has changed the row.
    const own = (s?: ListRowStep) => s?.by === person().id && s.source !== 'record';
    const last = since.find((s) => !own(s));
    const name = last?.by_name || l('somebody');
    const both = mine.filter(
        (c) =>
            ![valueOf(seen, c), valueOf(draft, c)].includes(valueOf(now, c)) &&
            !own(since.find((s) => s.changed.includes(c))),
    );
    const merged = (chosen: Record<string, string>) => {
        const all = { ...pick(draft, mine), ...chosen };
        const { label = now.label, ...data } = all;
        return { label, data: { ...now.data, ...data } };
    };
    if (!both.length) return store(typed, now, merged({}), last && l('meanwhile_merged', { name }));
    met.value = {
        name,
        clashes: both.map((c) => ({
            column: c,
            name: columnName(c),
            now: valueOf(draft, c),
            candidates: [
                { value: valueOf(draft, c), from: l('meanwhile_yours') },
                {
                    value: valueOf(now, c),
                    from: l('clash_by', { name, when: formatRelative(last?.at ?? now.updated_at) }),
                },
            ],
        })),
        save: (chosen) => store(typed, now, merged(chosen)),
    };
}

async function settle(chosen: Record<string, string>, attempt: Attempt) {
    await call('POST /api/v1/lists/{list}/rows/{row}/settle', {
        path,
        body: changeOf(row.value!.version, chosen),
        attempt,
    });
    await Promise.all([found.run(), list.run()]);
    showSnack(l('clash_done'));
}

const giving = ref(false);
const gift = useAttempt(() => found.data, { open: () => giving.value, read: () => found.run() });
async function remove() {
    const name = row.value!.label;
    const done = await confirm({
        title: l('row_delete_title', { name }),
        text: l('row_delete_text'),
        confirm: l('row_delete'),
        danger: true,
        work: () => call('DELETE /api/v1/lists/{list}/rows/{row}', { path }),
    });
    if (!done) return;
    await found.run();
    showSnack(l('row_deleted', { name }));
}

const restoring = ref(false);
const restored = useAttempt(() => row.value);
async function restore() {
    restoring.value = true;
    try {
        const { label } = await call('POST /api/v1/lists/{list}/rows/{row}/restore', {
            path,
            attempt: restored,
        });
        await found.run();
        showSnack(l('row_restored', { name: label }));
    } catch (e) {
        showSnack(errorText(e));
    } finally {
        restoring.value = false;
    }
}
</script>

<template>
    <AsyncView v-slot="{ data: x }" :of="list">
        <AsyncView v-slot="{ data }" :of="found">
            <PageHeader
                :title="data.row.label"
                :above="[...above('lists'), { label: x.title, to: at('lists', id) }]"
            />
            <Banner
                v-if="data.row.deleted_at"
                class="c-after-head"
                tone="warning"
                :heading="l('row_gone', { when: formatRelative(data.row.deleted_at) })"
            >
                {{ l('row_gone_text') }}
                <template v-if="can('list.edit')" #actions>
                    <Button :busy="restoring" @click="restore">{{ l('row_restore') }}</Button>
                </template>
            </Banner>
            <template v-else-if="data.row.conflict">
                <SettleRow
                    v-if="may"
                    :key="data.row.version"
                    :row="data.row"
                    :steps="data.steps"
                    :save="settle"
                />
                <Banner v-else class="c-after-head" tone="warning">{{ l('clash_title') }}</Banner>
            </template>
            <PageSection :heading="l('values')" :text="l('values_text')">
                <RowForm
                    v-if="may"
                    :list="x"
                    :row="data.row"
                    :sent="data.sent"
                    :button="l('row_save')"
                    :save="save"
                />
                <ValueList
                    v-else-if="x.properties.length"
                    :values="x.properties.map((c) => ({ name: c, text: data.row.data[c] || l('blank') }))"
                />
                <p v-else class="ui-muted">{{ l('no_columns') }}</p>
            </PageSection>
            <PageSection :heading="l('owner')" :text="l('owner_text')">
                <p>
                    {{
                        data.row.owner
                            ? l('owner_is', { name: data.row.owner_name || l('somebody') })
                            : l('owner_nobody')
                    }}
                </p>
                <div v-if="may && team.data?.length">
                    <Button :icon="iconPersonAdd" @click="giving = true">
                        {{ l(data.row.owner ? 'owner_change' : 'assign') }}
                    </Button>
                </div>
            </PageSection>
            <PageSection :heading="l('history')" :text="l('history_text')">
                <RowHistory :steps="data.steps" :more="data.more" :busy="older" @older="showOlder" />
            </PageSection>
            <PageSection v-if="may" :heading="l('row_delete')" :text="l('row_delete_text')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="remove">{{ l('row_delete') }}</Button>
                </div>
            </PageSection>
            <GiveRows
                v-if="giving"
                :list="id"
                :rows="[path.row]"
                :team="team.data ?? []"
                :attempt="gift"
                @close="giving = false"
                @done="found.run()"
            />
            <Meanwhile
                v-if="met"
                :key="met.clashes.length"
                :name="met.name"
                :clashes="met.clashes"
                :save="met.save"
                @close="met = undefined"
            />
        </AsyncView>
    </AsyncView>
</template>
