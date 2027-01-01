<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, provide, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError } from '@/lib/api/client';
import type { RecordDetail } from '@/lib/api/types.gen';
import { common, formatDateTime } from '@/lib/i18n';
import { lazily } from '@/lib/lazily';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import IconButton from '@/ui/IconButton.vue';
import {
    iconChevronLeft,
    iconChevronRight,
    iconDelete,
    iconDownload,
    iconEdit,
    iconMoreVert,
    iconPrint,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import Switch from '@/ui/Switch.vue';
import { useAsync } from '@/ui/use/async';
import NotFound from '../../frame/NotFound.vue';
import { useProject } from '../../project';
import { fileName, saveAs } from '../../save';
import { useTitle } from '../../title';
import AnswerGroup from './AnswerGroup.vue';
import { type Data, isEmpty, answersTo } from './answers';
import AsideDecision from './AsideDecision.vue';
import { bringBack, changeAll } from './bulk';
import type { State } from './filters';
import { correctable, lastList, useForm } from './form';
import KeyPanel from './KeyPanel.vue';
import RecordFacts from './RecordFacts.vue';
import RecordHistory from './RecordHistory.vue';
import RecordReview from './RecordReview.vue';
import { fileAddress } from './records';
import { filesOf, firstAnswers, type ShownRecord, shownKey } from './shown';
import { recordTitle } from './titles';
import { d } from './words';

// One record: its answers in the order of the form, and beside them what people decided about it.
const PlaceMap = lazily(() => import('./PlaceMap.vue'));
const route = useRoute();
const router = useRouter();
const form = useForm();
const { can } = useProject();
const id = route.params['record'] as string;

const found = useAsync((signal) => form.records.record(id, signal));
const missing = computed(() => found.error instanceof ApiError && found.error.code === 'not_found');
const title = computed(() => (found.data ? recordTitle(found.data.record) : ''));
useTitle(() => title.value);
/** Deleted: the page is about to go, and a reading that begins now would be cut off. */
let leaving = false;
watch(
    () => form.changes,
    () => {
        if (!leaving) void found.run();
    },
);

const all = ref(false);
const shown = reactive({
    id,
    files: computed(() => (found.data ? filesOf(found.data) : new Map())),
    missing: computed(() => new Set(found.data?.missing)),
    first: computed(() =>
        found.data ? firstAnswers(found.data.revisions, found.data.record.revision) : new Map(),
    ),
    flags: computed(() => found.data?.flags ?? []),
    all,
});
provide(shownKey, shown as ShownRecord);

/** Null when the answers cannot be read: sealed without the key, or not a record the form knows. */
const answers = (r: RecordDetail) => r.data as Data | null;
const hasPlaces = (data: Data) =>
    form.shape
        .ofSort('place', 'line')
        .some((f) => answersTo(form.shape, data, f.path).some((v) => !isEmpty(v)));
const unknown = (r: RecordDetail) => r.flags.filter((f) => f.code === 'unknown').map((f) => f.path);

/** The record before and after this one in the table the person came from. */
const near = computed(() => {
    const list = lastList(form.form.id);
    const at = list?.ids.indexOf(id) ?? -1;
    if (!list || at < 0) return null;
    return { before: list.ids[at - 1], after: list.ids[at + 1], n: at + 1, of: list.ids.length };
});
const back = computed(() => {
    const above = form.above();
    const list = lastList(form.form.id);
    // Back to the table as it was, with its filters.
    if (list) above[above.length - 1]!.to = form.at([], list.query);
    return above;
});

const inBin = computed(() => !!found.data?.record.deleted_at);
const mayCorrect = computed(
    () => can('submission.edit') && !!found.data && correctable(form, found.data.record),
);
const more = computed(() => [
    { id: 'xml', label: d('save_xml'), icon: iconDownload, disabled: !form.readable },
    { id: 'print', label: common('print'), icon: iconPrint },
    ...(can('submission.delete') && !inBin.value
        ? [{ id: 'delete', label: d('delete'), icon: iconDelete, danger: true, divider: true }]
        : []),
]);
async function choose(what: string) {
    if (what === 'print') print();
    if (what === 'xml')
        saveAs(
            new Blob([await form.records.xml(id)], { type: 'application/xml' }),
            fileName(title.value, 'xml'),
        );
    if (what === 'delete') await remove();
}

async function remove() {
    const ok = await confirm({
        title: d('delete_title', { n: 1 }),
        text: d('delete_text', { n: 1 }),
        confirm: d('delete_do', { n: 1 }),
        danger: true,
        work: changeAll('delete', form.form.id, [id]),
    });
    if (!ok) return;
    leaving = true;
    form.recount();
    showSnack(d('deleted', { n: 1 }), {
        label: d('undo_delete'),
        run: () => void bringBack(form.form.id, [id]).then(form.recount),
    });
    void router.push(back.value.at(-1)!.to);
}
const restoring = ref(false);
async function restore() {
    restoring.value = true;
    if (await bringBack(form.form.id, [id])) form.recount();
    restoring.value = false;
}
</script>

<template>
    <NotFound v-if="missing && !found.data" />
    <AsyncView v-else v-slot="{ data: r }" :of="found" :lines="10">
        <PageHeader :title="title" :above="back">
            <template #note>
                <span class="d-head-note">
                    <StatusChip :state="r.record.review as State" />
                    <span>{{
                        d('record_note', {
                            who: r.record.collector || d('nobody'),
                            when: formatDateTime(r.record.received_at),
                        })
                    }}</span>
                </span>
            </template>
            <template #actions>
                <span v-if="near" class="d-near ui-no-print">
                    <IconButton
                        :icon="iconChevronLeft"
                        :label="d('record_before')"
                        :disabled="!near.before"
                        :to="near.before && form.at([near.before])"
                    />
                    <span class="ui-caption ui-num">{{ d('record_of', { n: near.n, of: near.of }) }}</span>
                    <IconButton
                        :icon="iconChevronRight"
                        :label="d('record_after')"
                        :disabled="!near.after"
                        :to="near.after && form.at([near.after])"
                    />
                </span>
                <Button v-if="mayCorrect" class="ui-no-print" :icon="iconEdit" :to="form.at([id, 'correct'])">
                    {{ d('correct') }}
                </Button>
                <Menu :items="more" @choose="choose">
                    <template #trigger="{ props }">
                        <IconButton
                            v-bind="props"
                            class="ui-no-print"
                            :icon="iconMoreVert"
                            :label="common('more_options')"
                        />
                    </template>
                </Menu>
            </template>
        </PageHeader>

        <div class="ui-stack d-notices">
            <Banner v-if="inBin" tone="warning" :heading="d('in_bin')">
                {{ d('in_bin_text', { when: formatDateTime(r.record.deleted_at) }) }}
                <template v-if="can('submission.delete')" #actions>
                    <Button kind="text" :busy="restoring" @click="restore">{{ d('restore') }}</Button>
                </template>
            </Banner>
            <AsideDecision
                v-else-if="r.record.quarantine"
                :id="id"
                :reason="r.record.quarantine"
                :twin="r.same_instance.length ? form.at([id, 'twin']) : undefined"
            />
            <Banner v-if="r.record.conflict" tone="warning" :heading="d('conflict_heading')">
                {{ d('conflict_text') }}
                <template #actions>
                    <Button kind="text" :to="form.at([id, 'compare'])">{{ d('compare') }}</Button>
                </template>
            </Banner>
            <Banner v-if="unknown(r).length" tone="warning">
                {{ d('flag_unknown', { names: unknown(r).join(', ') }) }}
            </Banner>
            <Banner v-if="r.missing.length" tone="neutral">
                {{ d('files_wait', { n: r.missing.length }) }}
            </Banner>
            <Banner v-if="r.extra.length" tone="neutral">
                {{ d('files_extra', { n: r.extra.length }) }}
                <ul class="d-extra">
                    <li v-for="name in r.extra" :key="name">
                        <a :href="fileAddress(id, name)" :download="name">{{ name }}</a>
                    </li>
                </ul>
            </Banner>
            <KeyPanel v-if="r.record.sealed && !form.readable" />
        </div>

        <div class="d-record">
            <section class="d-answers" aria-labelledby="d-answers">
                <div class="d-aside-head">
                    <h2 id="d-answers" class="ui-title-s">{{ d('answers') }}</h2>
                    <Switch v-if="answers(r)" v-model="all" :label="d('show_empty')" />
                </div>
                <AnswerGroup v-if="answers(r)" plain :data="answers(r)!" />
                <p v-else class="ui-muted">
                    {{ d(r.record.sealed ? 'sealed_answers' : 'unreadable_answers') }}
                </p>
            </section>
            <div class="d-beside">
                <RecordReview
                    v-if="!r.record.quarantine"
                    :record="r"
                    :may="can('submission.review') && !inBin"
                />
                <RecordHistory :record="r" />
                <section v-if="answers(r) && hasPlaces(answers(r)!)" class="ui-stack ui-no-print">
                    <h2 class="ui-title-s">{{ d('places') }}</h2>
                    <Suspense><PlaceMap :data="answers(r)!" /></Suspense>
                </section>
                <RecordFacts :record="r" />
            </div>
        </div>
    </AsyncView>
</template>

<style>
.d-head-note {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-12);
}

.d-near {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-4);
}

.d-notices:not(:empty) {
    margin-block-end: var(--kds-space-24);
}

.d-extra {
    margin: var(--kds-space-4) 0 0;
    padding: 0;
    list-style: none;
    overflow-wrap: anywhere;
}

.d-record {
    display: grid;
    gap: var(--kds-space-48);
}

.d-answers {
    display: flex;
    flex-direction: column;
    min-inline-size: 0;
}

.d-beside {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-32);
    min-inline-size: 0;
}

.d-beside > section + section {
    padding-block-start: var(--kds-space-24);
    border-block-start: 1px solid var(--kds-color-divider);
}

@media (min-width: 75em) {
    .d-record {
        grid-template-columns: minmax(0, 1fr) 22rem;
        gap: var(--kds-space-48);
    }
}
</style>
