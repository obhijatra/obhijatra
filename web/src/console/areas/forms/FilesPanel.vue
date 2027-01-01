<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef } from 'vue';
import type { FormDraftOut, ListName } from '@/lib/api/types.gen';
import { common, formatBytes, formatList } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import FileDrop from '@/ui/FileDrop.vue';
import IconButton from '@/ui/IconButton.vue';
import ListRow from '@/ui/ListRow.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import Select from '@/ui/Select.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { iconCheckCircle, iconInfo, iconMoreVert, iconWarning } from '@/ui/icons/icons';
import { saveFrom } from '../../save';
import { partOf } from './parts';
import { match, merged, type Place, placesOf } from './files';
import { problemText } from './problems';
import { type Attached, attachedTo } from './save';
import { f } from './words';

// The pictures, sounds and lists that the form uses: what is there, what is missing, and where each
// comes from. Every change is saved at once.
const props = defineProps<{
    form: string;
    draft: FormDraftOut;
    /** The shared lists of the project; a list in the form can come from one of them. */
    lists: readonly ListName[];
    save: (files: Attached[]) => Promise<void>;
}>();

const places = computed(() => placesOf(props.draft));
const missing = computed(() => places.value.filter((x) => x.state === 'missing').length);
const wanted = computed(() => places.value.filter((x) => x.state !== 'unused').map((x) => x.name));
const now = () => attachedTo(props.draft.draft);

const busy = ref(false);
const failure = shallowRef<unknown>(null);
const strangers = ref<string[]>([]);

async function put(files: Attached[]) {
    busy.value = true;
    failure.value = null;
    try {
        await props.save(files);
    } catch (e) {
        failure.value = e;
    } finally {
        busy.value = false;
    }
}

async function add(files: File[]) {
    const { fits, others } = match(files, wanted.value);
    strangers.value = others.map((x) => x.name);
    if (fits.length) await put(merged(now(), fits));
}

// One hidden field serves the button of every row.
const input = useTemplateRef<HTMLInputElement>('input');
const target = ref('');
function choose(name: string) {
    target.value = name;
    input.value!.accept = /\.\w+$/.exec(name)?.[0] ?? '';
    input.value!.click();
}
async function chosen() {
    const file = input.value!.files?.[0];
    input.value!.value = '';
    strangers.value = [];
    if (file) await put(merged(now(), [{ name: target.value, file }]));
}

const drop = (name: string) => put(now().filter((x) => x.name !== name));

// A list from the project in place of a file: its rows then reach the devices as they change.
const asking = ref(false);
const list = ref<string | null>(null);
const listName = (id: string | undefined) => {
    const found = props.lists.find((l) => l.id === id);
    return found?.title || found?.name || '';
};
function askList({ name, list: fits }: Place) {
    target.value = name;
    list.value = fits ?? null;
    asking.value = true;
}
async function useList(name: string, id: string) {
    asking.value = false;
    await put(merged(now(), [{ name, list: id }]));
}

async function download(name: string) {
    failure.value = null;
    try {
        await saveFrom(partOf(props.form, props.draft.draft.version.id, 'files', name));
    } catch (e) {
        failure.value = e;
    }
}

const isTable = (name: string) => /\.csv$/i.test(name);
const items = (x: Place): MenuItem[] => [
    // A missing file has a button of its own, unless a list is proposed there.
    ...(x.state === 'there' || x.list
        ? [{ id: 'choose', label: f(x.list ? 'file_instead' : 'file_replace') }]
        : []),
    ...(x.state !== 'list' && x.state !== 'unused' && isTable(x.name) && props.lists.length
        ? [{ id: 'list', label: f('file_from_list') }]
        : []),
    ...(x.state === 'there' || x.state === 'unused' ? [{ id: 'download', label: common('download') }] : []),
    ...(x.state === 'unused' || x.state === 'there' || x.state === 'list'
        ? [{ id: 'remove', label: common('remove'), danger: true }]
        : []),
];
function act(x: Place, id: string) {
    if (id === 'choose') choose(x.name);
    else if (id === 'list') askList(x);
    else if (id === 'remove') void drop(x.name);
    else if (id === 'download') void download(x.name);
}
const note = (x: Place) =>
    x.state === 'list'
        ? f('file_list', { list: listName(x.list) })
        : x.state === 'own'
          ? f('file_own')
          : x.state === 'unused'
            ? f('file_unused')
            : x.state === 'there'
              ? formatBytes(x.size ?? 0)
              : '';
</script>

<template>
    <div class="ui-stack-l">
        <Banner v-if="missing" tone="warning">{{ f('files_missing', { n: missing }) }}</Banner>
        <ul class="ui-list" :aria-label="f('files')">
            <ListRow v-for="x in places" :key="x.name" :icon="x.icon" :title="x.name">
                <template #note>
                    <StatusChip v-if="x.state === 'missing'" tone="warning" :icon="iconWarning">
                        {{ x.list ? f('file_fits', { list: listName(x.list) }) : f('file_missing') }}
                    </StatusChip>
                    <StatusChip
                        v-else
                        :tone="x.state === 'unused' ? 'neutral' : 'success'"
                        :icon="x.state === 'unused' ? iconInfo : iconCheckCircle"
                    >
                        {{ note(x) }}
                    </StatusChip>
                </template>
                <template #end>
                    <Button
                        v-if="x.state === 'missing' && x.list"
                        kind="tonal"
                        :busy="busy"
                        :aria-label="f('file_take_list_named', { list: listName(x.list) })"
                        @click="useList(x.name, x.list)"
                    >
                        {{ f('file_take_list') }}
                    </Button>
                    <Button
                        v-else-if="x.state === 'missing'"
                        :busy="busy"
                        :aria-label="f('file_choose', { name: x.name })"
                        @click="choose(x.name)"
                    >
                        {{ common('file_choose') }}
                    </Button>
                    <Menu v-if="items(x).length" :items="items(x)" @choose="(id) => act(x, id)">
                        <template #trigger="{ props: trigger }">
                            <IconButton
                                v-bind="trigger"
                                :icon="iconMoreVert"
                                :label="f('file_actions', { name: x.name })"
                            />
                        </template>
                    </Menu>
                </template>
            </ListRow>
        </ul>
        <input ref="input" type="file" hidden @change="chosen" />
        <FileDrop
            multiple
            :label="f('files_add')"
            :hint="f('files_add_hint')"
            :busy="busy"
            :error="strangers.length ? f('files_strange', { names: formatList(strangers) }) : undefined"
            @files="add"
        />
        <Banner v-if="failure" tone="error">{{ problemText(failure) }}</Banner>
        <Dialog v-model:open="asking" :title="f('list_for', { name: target })">
            <div class="ui-stack">
                <p>{{ f('list_for_text') }}</p>
                <Select
                    v-model="list"
                    :label="f('list')"
                    :options="lists.map((l) => ({ value: l.id, label: l.title || l.name }))"
                />
            </div>
            <template #actions="{ close }">
                <Button kind="text" @click="close">{{ common('cancel') }}</Button>
                <Button kind="filled" :disabled="!list" @click="list && useList(target, list)">
                    {{ f('list_use') }}
                </Button>
            </template>
        </Dialog>
    </div>
</template>
