<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { Attempt } from '@/lib/api/attempt';
import { address, ApiError, call, send } from '@/lib/api/client';
import type { ListImportOut } from '@/lib/api/types.gen';
import { common, errorText, fieldErrors } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import FileDrop from '@/ui/FileDrop.vue';
import PageHeader from '@/ui/PageHeader.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import { useAttempt, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { sameFiles } from '../../samefiles';
import { columnsOf, type FileColumn, guessUses, ID, isMap, MAX_FILE, takeOver, type Uses } from './file';
import ImportColumns from './ImportColumns.vue';
import ImportResult from './ImportResult.vue';
import { LABEL, useList } from './list';
import { l } from './words';

const { can, at, above } = useProject();
const { id, list } = useList();

const file = shallowRef<File>();
const columns = shallowRef<FileColumn[]>([]);
const uses = ref<Uses>({});
const key = ref('');
const skip = ref(false);
/** What the server says would happen; undefined until it has looked at the file. */
const look = shallowRef<ListImportOut>();
const done = shallowRef<ListImportOut>();
const busy = ref<'' | 'look' | 'import'>('');
/** The columns of a new file are not known yet, so nothing can be said about them. */
const reading = ref(false);
const errors = ref<Record<string, string | undefined>>({});
const failure = ref<string>();
const outdated = ref(false);
/** An import was sent and no answer came, so the rows may be in the list or not. */
const doubt = ref(false);
/** Whether the file was sent only to look at it; trying again asks for the same. */
const looked = ref(true);
const attempt = new Attempt();
/** The file that was sent to be imported last. */
let sent: File[] = [];
const result = useTemplateRef<HTMLElement>('result');
let running: AbortController | undefined;

const handed = takeOver(id);
if (handed)
    watch(
        () => list.data,
        () => void take(handed.file, handed.uses),
        { once: true },
    );

/** Ends the look that runs, because something else is chosen now. Until the next one is over, nothing can be imported. */
function lookAgain(): AbortController {
    running?.abort();
    busy.value = 'look';
    failure.value = undefined; // "Try again" stands beside it
    return (running = new AbortController());
}

async function take(chosen: File, given?: Uses) {
    const mine = lookAgain();
    reading.value = true;
    file.value = chosen;
    done.value = look.value = undefined;
    errors.value = {};
    skip.value = false;
    if (doubt.value) await list.run();
    const found = isMap(chosen) ? [] : await columnsOf(chosen);
    if (running !== mine) return; // another one was chosen meanwhile
    reading.value = false;
    columns.value = found;
    if (!isMap(chosen) && !found.length) {
        busy.value = '';
        file.value = undefined;
        errors.value = { file: l('file_unreadable') };
        return;
    }
    uses.value = given ?? guessUses(columns.value, list.data!);
    key.value = usualKey();
    await run(true);
}

/** Rows without an ID would all be new, and a list that has them would have everything twice. */
function usualKey(): string {
    const used = Object.values(uses.value);
    const ids = isMap(file.value!) || used.includes(ID);
    return !ids && used.includes(LABEL) && list.data!.rows ? LABEL : '';
}

const nameless = computed(
    () =>
        !!file.value && !isMap(file.value) && !Object.values(uses.value).includes(LABEL) && key.value === '',
);

/** Asks the server to read the file: only to look, or to import it. */
async function run(dry: boolean): Promise<void> {
    running?.abort();
    const mine = (running = new AbortController());
    busy.value = dry ? 'look' : 'import';
    failure.value = undefined;
    errors.value = {};
    outdated.value = false;
    looked.value = dry;
    try {
        const map = Object.fromEntries(
            columns.value.map((c) => [`map.${c.index}`, uses.value[c.index] ?? '']),
        );
        const query = new URLSearchParams({
            format: isMap(file.value!) ? 'geojson' : 'csv',
            key: key.value,
            dry_run: String(dry),
            skip_refused: String(skip.value),
            ...map,
        });
        const url = address('POST /api/v1/lists/{list}/import', { path: { list: id } });
        const init = { body: file.value!, signal: mine.signal };
        if (!dry) {
            // Another file is another import, and the same one chosen again is not.
            if (!(await sameFiles(sent, [file.value!]))) attempt.over();
            sent = [file.value!];
        }
        const res = await send('POST', `${url}?${query}`, init, dry ? {} : { attempt });
        const out = (await res.json()) as ListImportOut;
        if (running !== mine) return;
        if (!dry) doubt.value = false;
        if (dry) look.value = out;
        else if (out.applied) {
            done.value = out;
            look.value = undefined;
            file.value = undefined;
            void list.run();
        } else {
            // Somebody changed the list since the last look, and now some lines do not fit.
            const sentNow = file.value;
            await run(true);
            outdated.value = file.value === sentNow;
            return;
        }
        busy.value = '';
        await nextTick();
        if (!dry) result.value?.focus();
    } catch (e) {
        doubt.value ||= attempt.unseen;
        if (running !== mine) return;
        busy.value = '';
        look.value = undefined;
        if (e instanceof ApiError && ['import_stopped', 'arrived_before'].includes(e.code)) {
            // At least a part of the file is in the list now, so it must not be sent once more.
            file.value = undefined;
            void list.run();
            errors.value = { file: errorText(e) };
            return;
        }
        errors.value = fieldErrors(e);
        const shown = ['file', 'key', ...columns.value.map((c) => `map.${c.index}`)];
        const rest = Object.entries(errors.value).filter(([k]) => !shown.includes(k));
        if (rest.length) failure.value = rest.map(([, text]) => text).join(' ');
        else if (
            !Object.keys(errors.value).length &&
            !(e instanceof ApiError && e.code === 'confirm_password')
        )
            failure.value = errorText(e);
    }
}

async function change(next: Uses) {
    uses.value = next;
    if (key.value && !Object.values(next).includes(key.value)) key.value = '';
    if (doubt.value) {
        const mine = lookAgain();
        await list.run();
        if (running !== mine) return; // something else was chosen meanwhile
        key.value ||= usualKey();
    }
    await run(true);
}
function find(by: string | undefined) {
    key.value = by ?? '';
    void run(true);
}

const adding = useAttempt(() => list.data);
async function addColumn(column: FileColumn, name: string) {
    const of = file.value;
    try {
        list.set(
            await call('POST /api/v1/lists/{list}/properties', {
                path: { list: id },
                body: { names: [name] },
                attempt: adding,
            }),
        );
        showSnack(l('import_added_column', { name }));
        if (file.value === of) await change({ ...uses.value, [column.index]: name });
    } catch (e) {
        failure.value = Object.values(fieldErrors(e))[0] ?? errorText(e);
    }
}

/** Whether lines are told apart by the ID that an export writes, unless something else is chosen. */
const byId = computed(() => ofMap.value || Object.values(uses.value).includes(ID));
const ofMap = computed(() => !!file.value && isMap(file.value));
const keys = computed(() => {
    // What the places of a map say of themselves is only known to the server.
    const used = new Set(
        ofMap.value
            ? [LABEL, ...list.data!.properties.filter((p) => p !== 'geometry')]
            : Object.values(uses.value),
    );
    return [
        { value: '', label: l(byId.value ? 'import_key_id' : 'import_key_none') },
        ...(used.has(LABEL) ? [{ value: LABEL, label: l('import_key_name') }] : []),
        ...list
            .data!.properties.filter((p) => used.has(p))
            .map((p) => ({ value: p, label: l('import_key_column', { name: p }) })),
    ];
});

/** Lines that are found neither by a column nor by an ID would be in the list twice. */
const twice = computed(() => doubt.value && !key.value && !!look.value?.created);
const none = { created: 0, updated: 0, unchanged: 0, problems: [] };
/** Nothing tells whether the rows of the file are in the list already, as after an import on another day. */
const strange = computed(() => {
    const { created, updated, unchanged, problems } = look.value ?? none;
    const known =
        updated > 0 || unchanged > 0 || problems.some((x) => /^row_(changed|deleted)$/.test(x.code));
    return !twice.value && !key.value && created > 0 && !known && !!list.data?.rows;
});
const good = computed(() => (look.value ? look.value.created + look.value.updated : 0));
/** The file ended in something that cannot be read, so no line after it was looked at. */
const broken = computed(() =>
    look.value?.problems.find((x) => x.code === 'file_broken' || (x.code === 'row_too_large' && !x.column)),
);
const unticked = ref(false);
function start() {
    unticked.value = !!look.value?.refused && !skip.value;
    if (!unticked.value) void run(false);
}
useUnsaved(() => !!file.value && busy.value === 'import');
</script>

<template>
    <AsyncView v-slot="{ data }" :of="list">
        <PageHeader
            :title="l('import_title')"
            :note="l('import_text', { list: data.title })"
            :above="[...above('lists'), { label: data.title, to: at('lists', id) }]"
        />
        <div v-if="done" ref="result" tabindex="-1" class="c-import-done">
            <Banner tone="success" :heading="l('import_done')">
                {{ l('import_done_text', { created: done.created, updated: done.updated }) }}
            </Banner>
            <div class="ui-cluster">
                <Button kind="filled" :to="at('lists', id)">{{ l('import_show') }}</Button>
                <Button @click="done = undefined">{{ l('import_again') }}</Button>
            </div>
        </div>
        <template v-else>
            <PageSection :heading="l('import_file')" :text="l('file_hint')">
                <p v-if="file" class="ui-strong c-import-name">{{ file.name }}</p>
                <FileDrop
                    accept=".csv,.tsv,.txt,.geojson,.json"
                    :hide-label="true"
                    :label="file ? l('file_other') : l('import_file')"
                    :max-bytes="MAX_FILE"
                    :busy="busy === 'import'"
                    :error="errors['file']"
                    @files="(files) => take(files[0]!)"
                />
            </PageSection>
            <section v-if="columns.length && !reading" class="c-import-part">
                <h2 class="ui-title">{{ l('import_columns') }}</h2>
                <p class="ui-muted">{{ l('import_columns_text') }}</p>
                <ImportColumns
                    :model-value="uses"
                    :columns="columns"
                    :list="data"
                    :errors="errors"
                    :may-add="can('list.manage')"
                    @update:model-value="change"
                    @add="addColumn"
                />
            </section>
            <section v-if="file && !reading" class="c-import-part">
                <div class="c-import-key">
                    <Select
                        :model-value="key"
                        :label="l('import_key')"
                        :hint="l('import_key_hint')"
                        :options="keys"
                        :error="errors['key']"
                        @update:model-value="find"
                    />
                </div>
                <Banner v-if="nameless" tone="warning">{{ l('which_name_needed') }}</Banner>
            </section>
            <section v-if="file" class="c-import-part c-import-what" aria-live="polite">
                <h2 class="ui-title">{{ l('import_what') }}</h2>
                <ProgressBar v-if="busy" hide-label :label="l('import_reads')" />
                <p v-if="busy === 'look'" class="ui-muted">{{ l('import_reads') }}</p>
                <Banner v-if="failure" tone="error">
                    {{ failure }}
                    <template v-if="!look && !busy" #actions>
                        <Button @click="run(looked)">{{ common('try_again') }}</Button>
                    </template>
                </Banner>
                <template v-if="look">
                    <Banner v-if="outdated" tone="warning">{{ l('import_changed_file') }}</Banner>
                    <Banner v-if="twice" tone="warning" :heading="l('import_doubt')">
                        {{ l('import_doubt_text') }}
                        <template #actions>
                            <Button :to="at('lists', id)">{{ l('import_show') }}</Button>
                        </template>
                    </Banner>
                    <Banner v-else-if="strange" tone="neutral">
                        {{ l(byId ? 'import_strange_ids' : 'import_strange', { n: data.rows ?? 0 }) }}
                    </Banner>
                    <ImportResult :result="look" />
                    <Banner v-if="broken" tone="error">{{ l('import_stopped', { n: broken.line }) }}</Banner>
                    <Banner v-else-if="!good" tone="neutral">{{ l('import_nothing') }}</Banner>
                    <template v-else>
                        <Checkbox
                            v-if="look.refused"
                            v-model="skip"
                            :label="l('import_skip', { n: look.refused })"
                            :error="unticked && !skip ? l('import_skip_needed') : undefined"
                        />
                        <div class="c-form-actions">
                            <Button kind="filled" :busy="busy !== ''" @click="start">
                                {{ l('import_do', { n: good }) }}
                            </Button>
                        </div>
                    </template>
                </template>
            </section>
        </template>
    </AsyncView>
</template>

<style>
.c-import-part {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    padding-block: var(--kds-space-32);
    border-block-start: 1px solid var(--kds-color-divider);
}

.c-import-what {
    gap: var(--kds-space-24);
}

.c-import-key {
    max-inline-size: 32rem;
}

.c-import-name {
    overflow-wrap: anywhere;
}

.c-import-done {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    max-inline-size: 40rem;
}
</style>
