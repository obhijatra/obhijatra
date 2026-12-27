<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import { call } from '@/lib/api/client';
import type { RecordDetail, RecordDifference } from '@/lib/api/types.gen';
import { common, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import TextArea from '@/ui/TextArea.vue';
import { useAttempt, useSubmit } from '../../form';
import { useProject } from '../../project';
import { say } from './answers';
import { useForm } from './form';
import { historyOf } from './history';
import RowsKept from './RowsKept.vue';
import { topic } from './titles';
import { d } from './words';

// What has happened to a record and what people wrote about it, newest first.
const props = defineProps<{ record: RecordDetail }>();
const emit = defineEmits<{ changed: [] }>();
const { shape } = useForm();
const { can } = useProject();
const steps = computed(() => historyOf(props.record, shape));

const FEW = 4;
const whole = ref<ReadonlySet<string>>(new Set());
const shown = (key: string, all: readonly RecordDifference[]) =>
    whole.value.has(key) ? all : all.slice(0, FEW);
const answer = (path: string, value: unknown) => {
    const field = shape.field(path);
    if (!field) return value === undefined ? d('nothing') : JSON.stringify(value);
    return say(shape, field, value) ?? d('nothing');
};

const MOST = 2000;
const writing = ref(false);
const comment = ref('');
const attempt = useAttempt(() => props.record, {
    open: () => writing.value,
    read: () => emit('changed'),
});
let sent = '';
const field = useTemplateRef<{ focus(): void }>('field');
/** In code, because browsers heed `autofocus` only once for each page they load. */
async function write() {
    writing.value = true;
    await nextTick();
    field.value?.focus();
}
const submit = useSubmit(
    ['note'],
    async () => {
        const note = comment.value.trim();
        if (note !== sent) attempt.over(); // another text is another comment
        sent = note;
        await call('POST /api/v1/submissions/{submission}/comments', {
            path: { submission: props.record.record.id },
            body: { note },
            attempt,
        });
        comment.value = '';
        writing.value = false;
        emit('changed');
    },
    () => ({
        note: !comment.value.trim()
            ? d('comment_empty')
            : [...comment.value.trim()].length > MOST
              ? d('note_long')
              : undefined,
    }),
);
function stop() {
    writing.value = false;
    submit.clear();
}
</script>

<template>
    <section class="ui-stack" aria-labelledby="d-history">
        <div class="d-aside-head">
            <h2 id="d-history" class="ui-title-s">{{ d('history') }}</h2>
            <Button
                v-if="can('submission.review') && !writing"
                kind="text"
                class="ui-no-print"
                @click="write"
            >
                {{ d('comment_add') }}
            </Button>
        </div>
        <form v-if="writing" class="ui-stack-s" novalidate @submit.prevent="submit.submit">
            <TextArea
                ref="field"
                v-model="comment"
                :label="d('comment')"
                :hint="d('comment_hint')"
                :limit="MOST"
                :error="submit.errors.note"
            />
            <Banner v-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
            <div class="ui-cluster">
                <Button kind="tonal" type="submit" :busy="submit.busy">{{ d('comment_do') }}</Button>
                <Button kind="text" :disabled="submit.busy" @click="stop">{{ common('cancel') }}</Button>
            </div>
        </form>
        <ol class="d-history">
            <li v-for="s in steps" :key="s.key" class="d-step">
                <span :class="['d-step-icon', `d-step-${s.tone}`]"><Icon size="s" :icon="s.icon" /></span>
                <div class="d-step-text">
                    <p class="ui-strong">{{ s.title }}</p>
                    <p class="ui-caption ui-muted">
                        {{ [s.who, formatDateTime(s.at, 'short')].filter(Boolean).join(' · ') }}
                    </p>
                    <p v-if="s.note" class="d-step-note">{{ s.note }}</p>
                    <ul v-if="s.differences.length" class="d-changes">
                        <li v-for="c in shown(s.key, s.differences)" :key="c.at">
                            {{
                                d('change', {
                                    question: topic(shape.labelAt(c.path, c.at)),
                                    from: answer(c.path, c.from),
                                    to: answer(c.path, c.to),
                                })
                            }}
                        </li>
                    </ul>
                    <Button
                        v-if="s.differences.length > FEW && !whole.has(s.key)"
                        kind="text"
                        class="c-flush"
                        @click="whole = new Set([...whole, s.key])"
                    >
                        {{ d('changes_all', { n: s.differences.length }) }}
                    </Button>
                    <p v-if="s.more" class="ui-caption ui-muted">{{ d('changes_more') }}</p>
                    <RowsKept v-if="s.kept.length" :rows="s.kept" />
                </div>
            </li>
        </ol>
    </section>
</template>

<style>
.d-history {
    display: flex;
    flex-direction: column;
}

.d-step {
    position: relative;
    display: flex;
    gap: var(--kds-space-12);
    padding-block-end: var(--kds-space-24);
}

/* The line that joins the steps. */
.d-step:not(:last-child)::before {
    position: absolute;
    inset-block: 2rem 0;
    inset-inline-start: 1rem;
    border-inline-start: 1px solid var(--kds-color-outline-variant);
    content: '';
}

.d-step-icon {
    display: grid;
    flex: none;
    place-items: center;
    inline-size: 2rem;
    block-size: 2rem;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-surface-container-high);
}

.d-step-success {
    color: var(--kds-color-success);
}

.d-step-warning {
    color: var(--kds-color-warning);
}

.d-step-error {
    color: var(--kds-color-error);
}

.d-step-info {
    color: var(--kds-color-primary);
}

.d-step-text {
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.d-changes {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-4);
    margin-block-start: var(--kds-space-4);
}
</style>
