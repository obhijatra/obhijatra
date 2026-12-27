<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { FormDraftOut, FormOut } from '@/lib/api/types.gen';
import { errors } from '@/lib/i18n/errors';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import TextArea from '@/ui/TextArea.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit } from '../../form';
import { useProject } from '../../project';
import { faultsOf, tryOpening } from './faults';
import { versionText } from './form';
import NoteList from './NoteList.vue';
import { trialOf } from './trial';
import { f } from './words';

// The last step: what is still in the way, what happens to the phones, and the button.
const props = defineProps<{ form: FormOut; draft: FormDraftOut }>();
const emit = defineEmits<{ published: [form: FormOut] }>();
/** What is new in this version, for the team. */
const notes = defineModel<string>({ required: true });

const project = useProject();
/** A form that lacks something cannot be opened yet, and is not published for that reason anyway. */
const opening = useAsync(async (signal) => {
    const { blocks, draft } = props.draft;
    if (blocks.length) return null;
    return tryOpening(draft.version, await trialOf(props.form.id, draft, project, signal));
});

const version = computed(() => props.draft.draft.version);
const has = (level: string) => props.draft.changes.some((c) => c.level === level);
const danger = computed(() => has('danger'));

const warnings = computed(() => [
    ...props.draft.warnings.map((w) => ({
        place: w.about ? f('list_named', { name: w.about }) : undefined,
        text: errors(errors.has(w.code) ? w.code : 'field_invalid'),
    })),
    ...(opening.data?.appOnly ? [{ text: opening.data.text }] : []),
]);
const asks = computed(() => danger.value || has('warn') || warnings.value.length > 0);
const blocks = computed(() => [
    ...props.draft.blocks.map((code) => {
        const key = `block_${code}`;
        const args = { version: versionText(version.value.version), n: props.draft.missing.length };
        return f.has(key) ? f(key, args) : code;
    }),
    ...(opening.data && !opening.data.appOnly ? [opening.data.text] : []),
    ...faultsOf(version.value).map((rule) => f('block_rule', { name: rule.name, reason: rule.reason })),
]);

const read = ref(false);
const submit = useSubmit(
    ['notes'],
    async (attempt) => {
        const form = await call('POST /api/v1/forms/{form}/publish', {
            path: { form: props.form.id },
            body: {
                base: version.value.saved_at,
                notes: notes.value,
                accept_warnings: read.value,
                accept_dangers: read.value,
            },
            attempt,
        });
        emit('published', form);
    },
    () => ({ read: !asks.value || read.value ? undefined : f('read_first') }),
);
</script>

<template>
    <div class="ui-stack-l">
        <NoteList v-if="warnings.length" tone="warning" :label="f('warnings')" :lines="warnings" />
        <Banner v-if="blocks.length" tone="warning" :heading="f('blocked')">
            <p v-if="blocks.length === 1">{{ blocks[0] }}</p>
            <ul v-else class="form-points">
                <li v-for="text in blocks" :key="text">{{ text }}</li>
            </ul>
            <template v-if="opening.data" #actions>
                <Button kind="text" :busy="opening.loading" @click="opening.run()">{{
                    f('check_again')
                }}</Button>
            </template>
        </Banner>
        <AsyncView v-else-if="opening.data === undefined" :of="opening" />
        <form v-else class="ui-stack-l" novalidate @submit.prevent="submit.submit">
            <p v-if="form.version">
                {{
                    f('publish_next', {
                        version: versionText(version.version),
                        before: versionText(form.version),
                    })
                }}
            </p>
            <p v-else>
                {{
                    f(form.access === 'listed' ? 'publish_first_listed' : 'publish_first', { n: form.people })
                }}
            </p>
            <TextArea
                v-model="notes"
                :label="f('notes')"
                :hint="f('notes_hint')"
                :rows="2"
                :limit="2000"
                optional
                :error="submit.errors['notes']"
            />
            <Checkbox
                v-if="asks"
                v-model="read"
                :label="f(danger ? 'read_danger' : 'read_warnings')"
                :hint="danger && form.kept !== null ? f('read_danger_hint', { n: form.kept }) : undefined"
                :error="submit.errors['read']"
            />
            <Banner v-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
            <div class="c-form-actions">
                <Button :kind="danger ? 'danger' : 'filled'" type="submit" :busy="submit.busy">
                    {{ f('publish_do', { version: versionText(version.version) }) }}
                </Button>
            </div>
        </form>
    </div>
</template>
