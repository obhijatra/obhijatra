<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconAudioFile,
    iconImage,
    iconMoreVert,
    iconUploadFile,
    iconVideocam,
    iconWarning,
} from '@/ui/icons/icons';
import Icon from '@/ui/Icon.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { useEditor } from '../editor';
import type { Item } from '../model/outline';
import { useSession } from '../session';
import { q } from '../words';
import { fileFor, fits, mediumFor, type Medium, named, setForAll, setForOne, takenNames } from './media';
import Notes from './Notes.vue';
import { useField, useFound, useLanguages } from './opened';

// One picture, sound or film of a question, as people will see it. A file that is chosen here goes along with the form.
const props = defineProps<{ item: Item; medium: Medium }>();
const emit = defineEmits<{ removed: [] }>();
const editor = useEditor();
const session = useSession();
const { languages, current } = useLanguages();
const found = useFound(() => props.item);

const ICONS = { image: iconImage, 'big-image': iconImage, audio: iconAudioFile, video: iconVideocam };
const ACCEPT = { image: 'image/*', 'big-image': 'image/*', audio: 'audio/*', video: 'video/*' };
const NAMES = {
    image: 'media_image',
    'big-image': 'media_big_image',
    audio: 'media_audio',
    video: 'media_video',
} as const;

const file = computed(() => fileFor(editor.book, props.item, props.medium, current.value));
const whose = computed(() => mediumFor(editor.book, props.item, props.medium));
const language = computed(
    () => languages.value.find(({ name }) => name === current.value)?.title || q('language_none'),
);
const there = computed(() => session.files.filter(({ name }) => fits(props.medium, name)));
const missing = computed(() => !!file.value && !session.files.some(({ name }) => name === file.value));

const address = shallowRef<string | null>(null);
let gone = false;
onBeforeUnmount(() => (gone = true));
watch(
    () => [file.value, session.files.find(({ name }) => name === file.value)] as const,
    async ([name]) => {
        const at = name ? await session.addressOf(name).catch(() => null) : null;
        if (!gone && name === file.value) address.value = at;
    },
    { immediate: true },
);

/** Whether the next file is for the language on screen alone, or the one that is missing. */
let own = false;
let bringing = false;
const input = useTemplateRef<HTMLInputElement>('input');
const choosing = ref(false);

function put(name: string) {
    const { id } = props.item;
    editor.change((book) => {
        const item = editor.outline.byId.get(id);
        if (!item) return book;
        return own
            ? setForOne(book, item, props.medium, name, current.value)
            : setForAll(book, id, props.medium, name);
    });
}
/** From the files of the form when there are some that fit, else from the device at once. */
function choose(alone = whose.value === 'each') {
    own = alone;
    bringing = false;
    if (there.value.length) choosing.value = true;
    else input.value?.click();
}
function chosen() {
    const one = input.value?.files?.[0];
    if (!one) return;
    input.value!.value = '';
    choosing.value = false;
    // The file that a cell names already keeps that name, so that the cell stays as it is.
    const { id } = props.item;
    const cells = { role: 'survey', id, key: props.medium, ...(own && { language: current.value }) } as const;
    const fresh = bringing
        ? new File([one], file.value, { type: one.type })
        : named(one, takenNames(session, editor.states, cells));
    session.addFiles([fresh]);
    if (!bringing) put(fresh.name);
    bringing = false;
}
function bring() {
    bringing = true;
    input.value?.click();
}
function take(name: string) {
    choosing.value = false;
    put(name);
}

const items = computed((): MenuItem[] => [
    { id: 'change', label: q('media_change') },
    ...(languages.value.length > 1 && whose.value !== 'each'
        ? [{ id: 'own', label: q('media_own', { language: language.value }) }]
        : []),
    ...(whose.value !== 'all' && file.value ? [{ id: 'all', label: q('media_for_all') }] : []),
    { id: 'remove', label: common('remove'), danger: true },
]);
function act(id: string) {
    own = whose.value === 'each';
    if (id === 'change') choose();
    else if (id === 'own') choose(true);
    else {
        own = own && id === 'remove';
        put(id === 'remove' ? '' : file.value);
        if (id === 'remove') emit('removed');
    }
}

const root = useTemplateRef<HTMLElement>('root');
useField(
    () => [props.medium],
    () => root.value?.querySelector<HTMLElement>('button')?.focus(),
);
defineExpose({ choose });
</script>

<template>
    <div ref="root" class="q-medium" role="group" :aria-label="q(NAMES[medium])">
        <template v-if="address">
            <img v-if="medium === 'image' || medium === 'big-image'" :src="address" alt="" />
            <audio v-else-if="medium === 'audio'" :src="address" controls :aria-label="file" />
            <video v-else :src="address" controls :aria-label="file" />
        </template>
        <div class="q-medium-line">
            <Icon :icon="missing ? iconWarning : ICONS[medium]" :class="{ 'q-medium-missing': missing }" />
            <div class="q-medium-words">
                <span class="q-medium-name">{{ file || q('media_not_in', { language }) }}</span>
                <span v-if="missing" class="ui-caption ui-muted">{{ q('media_missing') }}</span>
                <span v-if="whose === 'each' && file" class="ui-caption ui-muted">{{
                    q('media_only', { language })
                }}</span>
                <span v-if="whose === 'main'" class="ui-caption ui-muted">{{ q('media_main_only') }}</span>
            </div>
            <Button v-if="missing" kind="text" @click="bring">{{ q('media_bring') }}</Button>
            <Button v-else-if="!file" kind="text" @click="choose()">{{ q('media_choose') }}</Button>
            <Button v-else-if="whose === 'main'" kind="text" @click="act('all')">{{
                q('media_for_all')
            }}</Button>
            <Menu v-if="file" :items="items" @choose="act">
                <template #trigger="{ props: trigger }">
                    <IconButton
                        v-bind="trigger"
                        :icon="iconMoreVert"
                        :label="q('media_actions', { name: file })"
                    />
                </template>
            </Menu>
        </div>
        <Notes :found="found.at([medium])" />
        <input ref="input" type="file" :accept="ACCEPT[medium]" hidden @change="chosen" />
        <Dialog v-model:open="choosing" size="s" :title="q('media_choose')">
            <div class="ui-stack">
                <Button autofocus block kind="tonal" :icon="iconUploadFile" @click="input?.click()">{{
                    q('media_device')
                }}</Button>
                <div>
                    <h3 class="ui-label">{{ q('media_there') }}</h3>
                    <ul class="q-files">
                        <li v-for="{ name } in there" :key="name">
                            <button type="button" class="ui-press" @click="take(name)">
                                <Icon :icon="ICONS[medium]" /><span>{{ name }}</span>
                            </button>
                        </li>
                    </ul>
                </div>
            </div>
        </Dialog>
    </div>
</template>

<style>
.q-medium {
    display: grid;
    justify-items: start;
    gap: var(--kds-space-8);
    min-inline-size: 0;
}

.q-medium > :is(img, video) {
    max-block-size: 16rem;
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
    object-fit: contain;
}

.q-medium > audio {
    inline-size: 100%;
}

.q-medium-line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: end;
    gap: var(--kds-space-4) var(--kds-space-8);
    inline-size: 100%;
    color: var(--kds-color-on-surface-variant);
}

.q-medium-words {
    display: grid;
    flex: 1 1 12rem;
    min-inline-size: 0;
}

.q-medium-name {
    color: var(--kds-color-on-surface);
    overflow-wrap: anywhere;
}

.q-medium-missing {
    color: var(--kds-color-warning);
}

.q-files > li > button {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    inline-size: 100%;
    min-block-size: var(--ui-row);
    padding-inline: var(--kds-space-8);
    border-radius: var(--kds-radius-s);
    overflow-wrap: anywhere;
}
</style>
