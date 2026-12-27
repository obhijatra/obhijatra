<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Finished, FormSession, SessionFile, SessionOptions } from '@/engine/types';
import { OpenForm, type OpenedForm } from '@/fill';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconLock } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useUnsaved } from '../../form';
import NotFound from '../../frame/NotFound.vue';
import { useTitle } from '../../title';
import CorrectDialog from './CorrectDialog.vue';
import { correctable, useForm } from './form';
import { ListOutOfReach, sourceOf } from './formfiles';
import { recordTitle } from './titles';
import { d } from './words';

// Changes the answers of a record with the form it was made with, so that its rules still hold. What
// was answered before stays in the history of the record.
const route = useRoute();
const router = useRouter();
const form = useForm();
const id = route.params['record'] as string;

const found = useAsync(async (signal) => {
    const path = { submission: id };
    const detail = await call('GET /api/v1/submissions/{submission}', { path, signal });
    const { record } = detail;
    if (!correctable(form, record)) return { detail, source: null, options: null, files: [] };
    const [source, xml] = await Promise.all([
        sourceOf(form.form.id, record.version, signal),
        form.records.xml(id, record.revision),
    ]);
    const files = detail.files.map((f): SessionFile => ({
        ...f,
        blob: () => form.records.file(id, f.name, record.revision),
    }));
    const options: SessionOptions = {
        mode: 'edit',
        layout: 'single',
        record: { xml, files },
        language: form.shape.language,
        onEvent: ({ type }) => {
            if (type === 'change' || type === 'add' || type === 'remove') last = null;
        },
    };
    return { detail, source, options, files };
});
const missing = computed(() => found.error instanceof ApiError && found.error.code === 'not_found');
const noList = computed(() => found.error instanceof ListOutOfReach);
const title = computed(() => (found.data ? recordTitle(found.data.detail.record) : ''));
useTitle(() => [d('correct'), title.value].filter(Boolean).join(' – '));
const back = () => form.at([id]);

/** The finished record, until somebody changes an answer: with every try to finish it the end time is new. */
let last: Finished | null = null;
/** The answers being changed, and how they were when the form had opened. */
let begun: { session: FormSession; xml: string } | null = null;
const opened = ({ session }: OpenedForm) => (begun = { session, xml: session.save().xml });
const filler = useTemplateRef<InstanceType<typeof OpenForm>>('filler');
useUnsaved(
    () => begun !== null && begun.session.save().xml !== begun.xml,
    async () => filler.value?.keep(),
);
/** Everything is saved, or the form itself has asked. */
function leave() {
    begun = null;
    void router.push(back());
}

/** The same correction, also when the person has looked at the answers again before trying once more. */
const attempt = new Attempt();
/** The corrected record, while the person says why; answered by the dialog. Shallow, so that its files stay those the server has. */
const finished = shallowRef<{ record: Finished; end: (error?: unknown) => void } | null>(null);
function finalise(record: Finished): Promise<void> {
    last ??= record;
    return new Promise((resolve, reject) => {
        finished.value = {
            record: last!,
            end: (error) => {
                finished.value = null;
                if (error) reject(error);
                else resolve();
            },
        };
    });
}
const notYet = () => finished.value?.end(new DOMException('', 'AbortError'));
function saved(first: boolean) {
    finished.value?.end();
    form.recount();
    showSnack(d(first ? 'correct_first_saved' : 'correct_saved'));
    leave();
}
</script>

<template>
    <NotFound v-if="missing" />
    <EmptyState
        v-else-if="noList"
        :icon="iconLock"
        :heading="d('correct_list')"
        :text="d('correct_list_text')"
    >
        <template #actions>
            <Button :to="back()">{{ d('to_record') }}</Button>
        </template>
    </EmptyState>
    <AsyncView v-else v-slot="{ data }" :of="found" :lines="10">
        <PageHeader
            :title="d('correct_title', { name: title })"
            :note="d('correct_note')"
            :above="[...form.above(), { label: title, to: back() }]"
        />
        <EmptyState
            v-if="!data.source"
            :icon="iconLock"
            :heading="d('correct_not')"
            :text="d(data.detail.record.deleted_at ? 'correct_deleted' : 'correct_sealed')"
        >
            <template #actions>
                <Button :to="back()">{{ d('to_record') }}</Button>
            </template>
        </EmptyState>
        <template v-else>
            <Banner v-if="data.detail.record.conflict" tone="warning" class="c-after-head">
                {{ d('correct_conflict') }}
            </Banner>
            <div class="d-correct">
                <OpenForm
                    ref="filler"
                    embedded
                    purpose="office"
                    :source="data.source"
                    :options="data.options"
                    :on-finalise="finalise"
                    @opened="opened"
                    @leave="leave"
                />
            </div>
            <CorrectDialog
                v-if="finished"
                :id="id"
                :record="finished.record"
                :kept="data.files"
                :attempt="attempt"
                @saved="saved"
                @close="notYet"
            />
        </template>
    </AsyncView>
</template>

<style>
.d-correct {
    max-inline-size: 48rem;
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
    overflow: hidden;
}
</style>
