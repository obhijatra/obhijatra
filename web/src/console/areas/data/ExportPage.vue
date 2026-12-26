<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onScopeDispose, reactive, ref, watch } from 'vue';
import { address, ApiError, call, send } from '@/lib/api/client';
import type { ExportIn } from '@/lib/api/types.gen';
import { common, formatNumber } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import DateField from '@/ui/DateField.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconDownload, iconExpandMore } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { saveAs, saveFrom } from '../../save';
import { timeZone } from './charts';
import { FORMATS, FIRST_FORMATS, keptChoice, keepChoice, rulesOf, wantedOf } from './exporting';
import FilterBar from './FilterBar.vue';
import { type Part, selectionOf, useAsked } from './filters';
import { useForm } from './form';
import KeyPanel from './KeyPanel.vue';
import { opened } from './opened';
import QuestionPicker from './QuestionPicker.vue';
import { nameOf } from './shape';
import { d } from './words';

// Makes a file with the records of a form. The server writes it while the browser saves it; for an
// end-to-end encrypted form it is made here, from the records that were opened with the key.
const form = useForm();
const { shape } = form;
const of = useAsked();
const selection = computed(() => selectionOf(shape, of.asked.value));

const count = useAsync(async (signal) =>
    form.readable
        ? await form.records.page({ records: selection.value, limit: 1, count: true }, signal)
        : null,
);
watch(
    () => JSON.stringify([selection.value, form.readable]),
    () => void count.run(),
);

/** The day a record was received, from or until; the other conditions are chips. */
const dayOf = (op: Part['op']) =>
    computed<string | null>({
        get: () => of.asked.value.parts.find((p) => p.field === '@received' && p.op === op)?.value ?? null,
        set: (day) => {
            const others = of.asked.value.parts.filter((p) => p.field !== '@received' || p.op !== op);
            of.setParts([...others, ...(day ? [{ field: '@received', op, value: day }] : [])]);
        },
    });
const from = dayOf('gte');
const until = dayOf('lte');

const formats = computed(() => FORMATS.filter((f) => f.fits(shape) && (!form.sealed || f.here)));
const choice = reactive(keptChoice(form.form.id, shape));
const rules = computed(() => rulesOf(choice.format));
const more = ref(!FIRST_FORMATS.includes(choice.format));
watch(
    formats,
    (all) => {
        if (!all.some((f) => f.value === choice.format)) choice.format = all[0]!.value;
    },
    { immediate: true },
);
const offered = computed(() => formats.value.filter((f) => more.value || FIRST_FORMATS.includes(f.value)));

const questions = computed(() => wantedOf(shape, choice.format));
const picked = ref<ReadonlySet<string>>(new Set(choice.fields ?? []));
const some = computed({
    get: () => choice.fields !== null,
    set: (on) => {
        choice.fields = on ? [...picked.value] : null;
    },
});
watch(picked, (now) => {
    choice.fields = shape.fields.map((f) => f.path).filter((p) => now.has(p));
});
const chosen = () => questions.value.map((f) => f.path).filter((p) => choice.fields?.includes(p));

/** What the difference is, shown with the first question and the first choice of this very form. */
const headed = computed(() => {
    const first = shape.fields.find((f) => f.kind === 'value' && !f.meta && shape.words(f.label));
    return {
        words: first ? shape.label(first.path, choice.language) : '…',
        name: first ? nameOf(first.path) : '…',
    };
});
const answered = computed(() => {
    const first = shape.fields.find((f) => f.choices?.length);
    const code = first?.choices?.[0]?.value;
    return first && code ? { words: shape.choice(first.path, code, choice.language), name: code } : null;
});

const asked = (): ExportIn => ({
    format: choice.format,
    records: selection.value,
    ...(some.value && { fields: chosen() }),
    ...(rules.value.look && {
        headers: choice.headers,
        values: choice.values,
        groups: choice.groups,
        split: choice.split,
    }),
    ...(rules.value.language && { language: choice.language }),
    ...(rules.value.system && { system: choice.system }),
    ...(rules.value.mark && { bom: choice.bom }),
    time_zone: timeZone(),
});

/** How far a file is that is made here. */
const making = reactive({ on: false, done: 0, of: 0 });
let running: AbortController | undefined;
onScopeDispose(() => running?.abort());
const saved = ref('');

async function fromServer(): Promise<void> {
    const path = { form: form.form.id };
    const { id, name } = await call('POST /api/v1/forms/{form}/exports', { path, body: asked() });
    const file = address('GET /api/v1/forms/{form}/exports/{export}', { path: { ...path, export: id } });
    try {
        // What stands in the way is said here, and not by a page of the browser.
        await send('HEAD', file);
    } catch (e) {
        // An answer to HEAD has no words of its own.
        if (e instanceof ApiError && e.status === 429) throw new ApiError(429, 'too_many_exports');
        throw e;
    }
    saveFrom(file);
    saved.value = name;
}
async function fromHere(): Promise<void> {
    const mine = opened.get(form.form.id);
    if (!mine) return;
    const { signal } = (running = new AbortController());
    Object.assign(making, { on: true, done: 0, of: 0 });
    try {
        const { makeExport } = await import('./opened/export');
        const { file, name } = await makeExport(mine, shape, {
            asked: asked(),
            name: form.form.xml_form_id,
            signal,
            progress: (done, all) => Object.assign(making, { done, of: all }),
        });
        saveAs(file, name);
        saved.value = name;
    } catch (e) {
        if (!signal.aborted) throw e;
    } finally {
        making.on = false;
    }
}
const submit = useSubmit(
    ['fields'],
    async () => {
        saved.value = '';
        await (form.sealed ? fromHere() : fromServer());
        keepChoice(form.form.id, choice);
    },
    () => ({
        fields: some.value && !chosen().length ? d('export_fields_none') : undefined,
    }),
);
</script>

<template>
    <PageHeader :title="d('export')" :note="d('export_about')" :above="form.above()" />
    <EmptyState v-if="!form.singly" :heading="d('export_not')" :text="d('export_not_text')" />
    <template v-else>
        <KeyPanel v-if="form.sealed" />
        <p v-if="!form.readable" class="d-page-about">{{ d('export_sealed') }}</p>
        <form v-else novalidate @submit.prevent="submit.submit">
            <PageSection :heading="d('export_records')" :text="d('export_records_text')">
                <div class="ui-cluster"><FilterBar :of="of" :apart="['@received']" /></div>
                <div class="d-export-days">
                    <DateField v-model="from" :label="d('export_from')" optional :max="until ?? undefined" />
                    <DateField v-model="until" :label="d('export_until')" optional :min="from ?? undefined" />
                </div>
                <p role="status">
                    <template v-if="count.data">
                        <strong>{{
                            d(count.data.more ? 'export_n_more' : 'records_count', {
                                n: count.data.total,
                            })
                        }}</strong>
                        <span class="ui-muted"> · {{ d('export_left_out') }}</span>
                    </template>
                </p>
            </PageSection>
            <PageSection :heading="d('export_kind')">
                <RadioGroup
                    v-model="choice.format"
                    hide-label
                    :label="d('export_kind')"
                    :options="
                        offered.map((f) => ({
                            value: f.value,
                            label: d(`f_${f.value}`),
                            hint: d(`f_${f.value}_hint`),
                        }))
                    "
                />
                <div v-if="offered.length < formats.length">
                    <Button kind="text" class="c-flush" :icon="iconExpandMore" @click="more = true">
                        {{ d('export_kinds_more') }}
                    </Button>
                </div>
            </PageSection>
            <PageSection
                :heading="d('export_questions')"
                :text="choice.format === 'media' ? d('export_questions_media') : undefined"
            >
                <RadioGroup
                    v-model="some"
                    hide-label
                    :label="d('export_questions')"
                    :error="submit.errors['fields']"
                    :options="[
                        { value: false, label: d('export_all') },
                        { value: true, label: d('export_some') },
                    ]"
                />
                <QuestionPicker v-if="some" v-model="picked" :fields="questions" />
            </PageSection>
            <PageSection
                v-if="rules.look || rules.system || rules.language || rules.mark"
                :heading="d('export_look')"
            >
                <template v-if="rules.look">
                    <RadioGroup
                        v-model="choice.headers"
                        :label="d('export_headers')"
                        :options="[
                            { value: 'labels', label: d('export_headers_labels', { example: headed.words }) },
                            { value: 'names', label: d('export_headers_names', { example: headed.name }) },
                        ]"
                    />
                    <RadioGroup
                        v-if="answered"
                        v-model="choice.values"
                        :label="d('export_values')"
                        :options="[
                            {
                                value: 'labels',
                                label: d('export_values_labels', { example: answered.words }),
                            },
                            { value: 'names', label: d('export_values_names', { example: answered.name }) },
                        ]"
                    />
                </template>
                <Select
                    v-if="rules.language && shape.languages.length > 1"
                    v-model="choice.language"
                    width="m"
                    :label="d('export_language')"
                    :options="shape.languages.map((l) => ({ value: l, label: l }))"
                />
                <div>
                    <template v-if="rules.look">
                        <Checkbox
                            v-model="choice.split"
                            :label="d('export_split')"
                            :hint="d('export_split_hint')"
                        />
                        <Checkbox
                            v-model="choice.groups"
                            :label="d('export_groups')"
                            :hint="d('export_groups_hint')"
                        />
                    </template>
                    <Checkbox
                        v-if="rules.system"
                        v-model="choice.system"
                        :label="d('export_system')"
                        :hint="d('export_system_hint', { zone: timeZone() })"
                    />
                    <Checkbox
                        v-if="rules.mark"
                        v-model="choice.bom"
                        :label="d('export_bom')"
                        :hint="d('export_bom_hint')"
                    />
                </div>
            </PageSection>
            <PageSection :heading="d('export_care')" :text="d('export_care_text')">
                <Banner tone="warning">
                    {{ d('export_personal') }}
                    {{ d(form.sealed ? 'export_personal_here' : 'export_personal_noted') }}
                </Banner>
                <Banner v-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
                <template v-if="making.on">
                    <ProgressBar
                        :label="d('export_making')"
                        :value="making.of ? making.done : undefined"
                        :max="making.of || undefined"
                        :amount="
                            making.of
                                ? d('key_progress', {
                                      n: formatNumber(making.done),
                                      of: formatNumber(making.of),
                                  })
                                : undefined
                        "
                    />
                    <div class="c-form-actions">
                        <Button @click="running?.abort()">{{ common('cancel') }}</Button>
                    </div>
                </template>
                <p v-else-if="count.data && !count.data.total" class="ui-muted">{{ d('export_none') }}</p>
                <div v-else class="c-form-actions">
                    <Button kind="filled" type="submit" :icon="iconDownload" :busy="submit.busy">
                        {{
                            count.data && !count.data.more
                                ? d('export_do', { n: count.data.total })
                                : d('export_do_all')
                        }}
                    </Button>
                </div>
                <p v-if="saved" role="status">{{ d('export_saved', { name: saved }) }}</p>
            </PageSection>
        </form>
    </template>
</template>

<style>
.d-export-days {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(15rem, 100%), 1fr));
    gap: var(--kds-space-16);
}
</style>
