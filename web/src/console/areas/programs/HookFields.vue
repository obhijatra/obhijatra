<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { FormOut } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import { questionAt, questionsIn } from '../forms/schema';
import { EVENTS, type HookDraft, kindText, MOST_HEADERS } from './hook';
import { o } from './words';

// What a webhook is made of, when it is made and when it is changed.
const props = defineProps<{
    errors: Readonly<Record<string, string | undefined>>;
    forms: readonly FormOut[];
    /** Whether this person may let answers leave the server. */
    answers: boolean;
    /** The headers whose value the server has. */
    kept?: readonly string[] | undefined;
}>();
const draft = defineModel<HookDraft>({ required: true });

const forms = computed(() => {
    const all = props.forms.filter((f) => f.version_id).map((f) => ({ value: f.id, label: f.name }));
    const now = draft.value.form;
    const gone = now && !all.some((f) => f.value === now) ? [{ value: now, label: o('hook_form_gone') }] : [];
    return [{ value: '', label: o('hook_all_forms') }, ...all, ...gone];
});
/** What was chosen when the page opened. A newer version of the form may have dropped some of it. */
const had = ref(draft.value.fields);
/** Questions belong to one form, so for all forms there is nothing to choose from. */
function choose(form: string) {
    draft.value.form = form;
    draft.value.fields = [];
    had.value = [];
    if (!form && draft.value.answers === 'chosen') draft.value.answers = 'none';
}

const schema = useAsync(async (signal) => {
    const form = props.forms.find((f) => f.id === draft.value.form);
    if (!form?.version_id || draft.value.answers !== 'chosen') return null;
    const path = { form: form.id, version: form.version_id };
    return (await call('GET /api/v1/forms/{form}/versions/{version}', { path, signal })).schema;
});
watch([() => draft.value.form, () => draft.value.answers], () => schema.run());
const questions = computed(() => {
    if (!schema.data) return [];
    const now = questionsIn(schema.data).map((f) => ({
        path: f.path,
        label: questionAt(f.path, schema.data!),
    }));
    const older = had.value.filter((path) => !now.some((f) => f.path === path));
    // A question that people cannot change any more is none to choose from, but its answers still go out.
    const still = (path: string) => schema.data!.fields.some((f) => f.path === path && f.kind === 'value');
    return [
        ...now,
        ...older.map((path) => ({
            path,
            label: still(path) ? questionAt(path, schema.data!) : o('hook_field_old', { name: path }),
        })),
    ];
});

const turn = (list: readonly string[], x: string, on: boolean) =>
    on ? [...list, x] : list.filter((y) => y !== x);
const isKept = (name: string) => !!props.kept?.some((k) => k.toLowerCase() === name.trim().toLowerCase());
</script>

<template>
    <PageSection :heading="o('hook_where')" :text="o('hook_where_text')">
        <TextField
            v-model="draft.name"
            autocomplete="off"
            :label="o('hook_name')"
            :hint="o('hook_name_hint')"
            :error="errors['name']"
        />
        <TextField
            v-model="draft.url"
            type="url"
            autocomplete="off"
            spellcheck="false"
            placeholder="https://"
            :label="o('hook_address')"
            :error="errors['url']"
        />
        <fieldset class="ui-stack">
            <legend class="ui-label">{{ o('hook_headers') }}</legend>
            <p class="ui-caption ui-muted">{{ o('hook_headers_text') }}</p>
            <div v-for="(h, i) in draft.headers" :key="i" class="c-row">
                <TextField
                    v-model="h.name"
                    autocomplete="off"
                    autocapitalize="off"
                    spellcheck="false"
                    :label="o('hook_header_name')"
                />
                <TextField
                    v-model="h.value"
                    autocomplete="off"
                    autocapitalize="off"
                    spellcheck="false"
                    :label="o('hook_header_value')"
                    :placeholder="isKept(h.name) ? o('hook_header_kept') : undefined"
                />
                <IconButton
                    :icon="iconClose"
                    :label="o('hook_header_drop', { name: h.name })"
                    @click="draft.headers.splice(i, 1)"
                />
            </div>
            <p v-if="errors['headers']" class="c-error" role="alert">{{ errors['headers'] }}</p>
            <div v-if="draft.headers.length < MOST_HEADERS">
                <Button :icon="iconAdd" @click="draft.headers.push({ name: '', value: '' })">{{
                    o('hook_header_add')
                }}</Button>
            </div>
        </fieldset>
    </PageSection>
    <PageSection :heading="o('hook_when')" :text="o('hook_when_text')">
        <fieldset>
            <legend class="ui-label">{{ o('hook_events') }}</legend>
            <Checkbox
                v-for="e in EVENTS"
                :key="e"
                :label="kindText(e)"
                :model-value="draft.events.includes(`record.${e}`)"
                @update:model-value="draft.events = turn(draft.events, `record.${e}`, $event)"
            />
            <p v-if="errors['events']" class="c-error" role="alert">{{ errors['events'] }}</p>
        </fieldset>
        <Select
            :label="o('hook_form')"
            :options="forms"
            :error="errors['form']"
            :model-value="draft.form"
            @update:model-value="choose($event ?? '')"
        />
    </PageSection>
    <PageSection :heading="o('hook_what')" :text="o('hook_what_text')">
        <RadioGroup
            v-model="draft.answers"
            :label="o('hook_answers')"
            :hint="answers ? undefined : o('hook_answers_not')"
            :options="[
                { value: 'none', label: o('hook_answers_none'), hint: o('hook_answers_none_hint') },
                {
                    value: 'chosen',
                    label: o('hook_answers_chosen'),
                    hint: draft.form ? undefined : o('hook_answers_chosen_hint'),
                    disabled: !answers || !draft.form,
                },
                {
                    value: 'all',
                    label: o('hook_answers_all'),
                    hint: o('hook_answers_all_hint'),
                    disabled: !answers,
                },
            ]"
            :error="errors['answers']"
        />
        <fieldset v-if="draft.answers === 'chosen'" class="c-questions">
            <legend class="ui-label">{{ o('hook_fields') }}</legend>
            <Checkbox
                v-for="q in questions"
                :key="q.path"
                :label="q.label"
                :model-value="draft.fields.includes(q.path)"
                @update:model-value="draft.fields = turn(draft.fields, q.path, $event)"
            />
            <p v-if="errors['fields']" class="c-error" role="alert">{{ errors['fields'] }}</p>
        </fieldset>
        <Banner v-if="draft.answers !== 'none' && !answers" tone="warning">{{
            o('hook_answers_not')
        }}</Banner>
    </PageSection>
</template>
