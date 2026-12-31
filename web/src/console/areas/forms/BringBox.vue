<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue';
import type { LoadProgress } from '@/converter/types';
import { Attempt } from '@/lib/api/attempt';
import { common, formatBytes } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import FileDrop from '@/ui/FileDrop.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import { useUnsaved } from '../../form';
import { sameFiles } from '../../samefiles';
import { bring, type Brought, holdConverter, sortFiles, stopConverter } from './bring';
import NoteList from './NoteList.vue';
import { line } from './notes';
import { problemText } from './problems';
import { converted, f } from './words';

// Takes the spreadsheet of a form, turns it into a form here in the browser, shows what must be
// corrected first, and hands a form without mistakes to `save`.
const props = defineProps<{
    label: string;
    hint?: string | undefined;
    /** The versions published already, newest first. */
    versions?: readonly string[] | undefined;
    /**
     * Saves the form; others are the files that were chosen together with it. It can give what
     * happens next, such as going to another page: by then nothing here waits to be saved.
     */
    save: (form: Brought, others: File[], attempt: Attempt) => Promise<void | (() => unknown)>;
}>();

const phase = ref<LoadProgress | 'convert' | 'save' | null>(null);
const failure = shallowRef<unknown>(null);
const result = shallowRef<Brought | null>(null);
const name = ref('');
const chosen = shallowRef<File[]>([]);
let others: File[] = [];
let turn = 0;
const attempt = new Attempt();
/** The files that were saved, or may have been, last. */
let sent: File[] = [];

async function take(files: File[]) {
    chosen.value = files;
    result.value = null;
    await go();
}

/** Does what is still to be done, so that a lost connection costs only the step it interrupted. */
async function go() {
    const mine = ++turn;
    failure.value = null;
    try {
        if (!result.value) {
            const sorted = await sortFiles(chosen.value);
            others = sorted.others;
            name.value = sorted.form.kind === 'sheets' ? sorted.form.book : sorted.form.file.name;
            phase.value = 'convert';
            const form = await bring(sorted.form, { versions: props.versions ?? [] }, (p) => {
                if (mine === turn) phase.value = p;
            });
            if (mine !== turn) return;
            result.value = form;
        }
        if (result.value.xform === null) return;
        phase.value = 'save';
        // Another file is another form, and the same one chosen again is not, unless it was refused: then
        // nothing was saved.
        if (!attempt.unseen || !(await sameFiles(sent, chosen.value))) attempt.over();
        sent = chosen.value;
        const next = await props.save(result.value, others, attempt);
        result.value = null;
        phase.value = null;
        await next?.();
    } catch (e) {
        if (mine === turn) failure.value = e;
    } finally {
        if (mine === turn) phase.value = null;
    }
}

/** Fetching the converter takes minutes on a slow line; nobody has to wait for the end of it. */
function cancel() {
    turn++;
    phase.value = null;
    stopConverter();
}

const errors = computed(() => (result.value?.errors ?? []).map(line));
const progress = computed(() => {
    const p = phase.value;
    if (p === null) return null;
    if (p === 'save') return { label: f('saving_draft') };
    if (p === 'convert') return { label: f('converting', { name: name.value }) };
    if (p.phase !== 'download') return { label: converted('progress_start') };
    return {
        label: f('fetching'),
        value: p.loaded,
        max: p.total,
        amount: f('fetched', { loaded: formatBytes(p.loaded), total: formatBytes(p.total) }),
        note: f('fetching_note'),
    };
});

useUnsaved(() => phase.value === 'save' || (failure.value !== null && !!result.value?.xform));
const release = holdConverter();
onBeforeUnmount(() => {
    turn++;
    release();
});
defineExpose({
    take,
    /** Forgets a form that could not be saved, because it is going to be saved elsewhere. */
    forget() {
        result.value = null;
        failure.value = null;
    },
});
</script>

<template>
    <div class="ui-stack-l">
        <FileDrop multiple :label="label" :hint="hint" :busy="phase !== null" @files="take" />
        <div v-if="progress" class="ui-stack">
            <ProgressBar v-bind="progress" />
            <div v-if="phase !== 'save'">
                <Button kind="text" class="c-flush" @click="cancel">{{ common('cancel') }}</Button>
            </div>
        </div>
        <Banner v-if="failure" tone="error" :heading="f(result ? 'not_saved' : 'not_brought')">
            {{ problemText(failure) }}
            <template #actions>
                <slot name="way-on" :error="failure" :files="chosen" />
                <Button kind="text" @click="go">{{ common('try_again') }}</Button>
            </template>
        </Banner>
        <section v-if="errors.length" class="ui-stack" role="alert">
            <h2 class="ui-title-s">{{ f('to_correct', { n: errors.length, name }) }}</h2>
            <p class="ui-prose">{{ f('to_correct_text') }}</p>
            <NoteList tone="error" :label="f('mistakes')" :lines="errors" />
        </section>
    </div>
</template>
