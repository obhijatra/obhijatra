<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import { errors as errorWords } from '@/lib/i18n/errors';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import FileDrop from '@/ui/FileDrop.vue';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { useSubmit, useUnsaved } from '../../form';
import { useProject } from '../../project';
import { columnsOf, type FileColumn, handOver, likelyName, MAX_FILE, propertyName, type Uses } from './file';
import { DEFAULT_RULES, LABEL } from './list';
import { l } from './words';

const { project, at, above } = useProject();
const router = useRouter();

const title = ref('');
const name = ref('');
// The name in forms follows the title until somebody writes it themselves.
const own = ref(false);
watch(title, (text) => {
    if (!own.value) name.value = /[A-Za-z]/.test(text) ? listName(text) : '';
});
const listName = (text: string) => propertyName(text, []).toLowerCase().replaceAll('.', '_');

const start = ref<'file' | 'empty'>('file');
const file = shallowRef<File>();
const columns = shallowRef<FileColumn[]>([]);
const naming = ref<number>();
const taken = ref<ReadonlySet<number>>(new Set());
const typed = ref('');
const fileError = ref<string>();

async function choose(chosen: File) {
    fileError.value = undefined;
    const found = await columnsOf(chosen);
    if (!found.length) {
        file.value = undefined;
        columns.value = [];
        fileError.value = l('file_unreadable');
        return;
    }
    file.value = chosen;
    columns.value = found.filter((c) => c.name);
    naming.value = likelyName(columns.value)?.index;
    taken.value = new Set(columns.value.filter((c) => !c.name.startsWith('__')).map((c) => c.index));
    if (!title.value) title.value = chosen.name.replace(/\.[^.]*$/, '').replace(/[_-]+/g, ' ');
}

/** The columns that the list gets, with the names they have there. */
const wanted = computed(() => {
    const out = new Map<number, string>();
    for (const c of columns.value)
        if (c.index !== naming.value && taken.value.has(c.index))
            out.set(c.index, propertyName(c.name, [...out.values()]));
    return out;
});
function tick(c: FileColumn, on: boolean) {
    const next = new Set(taken.value);
    if (on) next.add(c.index);
    else next.delete(c.index);
    taken.value = next;
}

let done = false;
useUnsaved(() => !done && (title.value.trim() !== '' || !!file.value || typed.value.trim() !== ''));

const form = useSubmit(
    ['title', 'name', 'file', 'naming', 'properties'],
    async (attempt) => {
        const fromFile = start.value === 'file';
        const lines = typed.value.split('\n').map((x) => x.trim());
        const list = await call('POST /api/v1/projects/{project}/lists', {
            path: { project: project.id },
            body: {
                title: title.value,
                name: name.value.trim(),
                properties: fromFile ? [...wanted.value.values()] : lines.filter(Boolean),
                settings: DEFAULT_RULES,
            },
            attempt,
        });
        done = true;
        if (fromFile) {
            const uses: Uses = { ...Object.fromEntries(wanted.value), [naming.value!]: LABEL };
            handOver(list.id, file.value!, uses);
            await router.replace(at('lists', list.id, 'import'));
        } else await router.replace(at('lists', list.id));
        showSnack(l('made'));
    },
    () => ({
        title: title.value.trim() ? undefined : errorWords('title_invalid'),
        name: name.value.trim() ? undefined : errorWords('list_name_invalid'),
        ...(start.value === 'file'
            ? {
                  file: file.value ? undefined : l('file_needed'),
                  naming: !file.value || naming.value !== undefined ? undefined : l('which_name_needed'),
              }
            : {}),
    }),
);
</script>

<template>
    <PageHeader :title="l('new')" :note="l('new_text')" :above="above('lists')" />
    <form class="c-form" novalidate :inert="form.busy" @submit.prevent="form.submit">
        <RadioGroup
            v-model="start"
            :label="l('start')"
            :options="[
                { value: 'file', label: l('start_file'), hint: l('start_file_hint') },
                { value: 'empty', label: l('start_empty'), hint: l('start_empty_hint') },
            ]"
        />
        <template v-if="start === 'file'">
            <div class="ui-stack-s">
                <FileDrop
                    accept=".csv,.tsv,.txt"
                    :label="l('file')"
                    :hint="l('file_hint')"
                    :max-bytes="MAX_FILE"
                    :error="fileError ?? form.errors['file']"
                    @files="(files) => choose(files[0]!)"
                />
                <p v-if="file" class="ui-strong c-import-name">{{ file.name }}</p>
            </div>
            <template v-if="columns.length">
                <Select
                    v-model="naming"
                    :label="l('which_name')"
                    :hint="l('which_name_hint')"
                    :placeholder="l('column_choose')"
                    :options="
                        columns.map((c) => ({
                            value: c.index,
                            label: c.example ? `${c.name} (${c.example})` : c.name,
                        }))
                    "
                    :error="form.errors['naming']"
                />
                <fieldset class="ui-stack c-columns">
                    <legend class="ui-label">{{ l('which_columns') }}</legend>
                    <p class="ui-caption ui-muted">{{ l('which_columns_hint') }}</p>
                    <Checkbox
                        v-for="c in columns.filter((x) => x.index !== naming && !x.name.startsWith('__'))"
                        :key="c.index"
                        :model-value="taken.has(c.index)"
                        :label="c.example ? `${c.name} (${c.example})` : c.name"
                        :hint="
                            wanted.has(c.index) && wanted.get(c.index) !== c.name
                                ? l('column_becomes', { name: wanted.get(c.index)! })
                                : undefined
                        "
                        @update:model-value="(on) => tick(c, on)"
                    />
                    <p v-if="form.errors['properties']" class="c-error">{{ form.errors['properties'] }}</p>
                </fieldset>
            </template>
        </template>
        <TextField
            v-model="title"
            :label="l('title')"
            :hint="l('title_hint')"
            :error="form.errors['title']"
        />
        <TextField
            v-model="name"
            code
            :label="l('name')"
            :hint="l('name_hint')"
            :error="form.errors['name']"
            @input="own = true"
        />
        <TextArea
            v-if="start === 'empty'"
            v-model="typed"
            :rows="4"
            :label="l('columns_typed')"
            :hint="l('columns_typed_hint')"
            :error="form.errors['properties']"
        />
        <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        <div class="c-form-actions">
            <Button kind="filled" type="submit" :busy="form.busy">
                {{ l(start === 'file' ? 'make_next' : 'make') }}
            </Button>
            <Button kind="text" :to="at('lists')">{{ common('cancel') }}</Button>
        </div>
    </form>
</template>

<style>
.c-columns {
    margin: 0;
    padding: 0;
    border: 0;
}
</style>
