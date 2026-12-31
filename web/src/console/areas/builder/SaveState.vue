<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import Icon from '@/ui/Icon.vue';
import {
    iconCloudDone,
    iconCloudOff,
    iconCloudSync,
    iconError,
    iconGroup,
    iconWarning,
} from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import { useDownload } from './download';
import { type Saving, useSession } from './session';
import { s } from './words';

// Whether the server has what is on screen, in the header of the page. When it has not, when a file could not be saved,
// or when nobody can say whether the form has mistakes, a press tells more.
const session = useSession();

const ICONS: Record<Saving, IconShape> = {
    saved: iconCloudDone,
    waiting: iconCloudSync,
    saving: iconCloudSync,
    offline: iconCloudOff,
    refused: iconError,
    conflict: iconGroup,
};
const text = computed(() => {
    const { saving } = session;
    if (saving === 'saved') return s(session.savedAt ? 'saved' : 'untouched');
    return s(saving === 'waiting' ? 'saving' : saving);
});
const trouble = computed(() => ['offline', 'refused', 'conflict'].includes(session.saving));
const lost = computed(() => !trouble.value && session.lost.length > 0);
const unchecked = computed(() => !trouble.value && !lost.value && !!session.unchecked);
const calm = computed(() => !trouble.value && !lost.value && !unchecked.value);
const sign = computed(() => {
    if (lost.value) return s('files_lost', { n: session.lost.length });
    return unchecked.value ? s('not_checked') : text.value;
});

const open = ref(false);
const busy = ref(false);
const { download, downloading } = useDownload();
function tell() {
    if (session.saving === 'conflict') session.deciding = true;
    else open.value = true;
}
async function save() {
    busy.value = true;
    await session.save();
    busy.value = false;
}

// Saving goes on without a word, or a screen reader would speak after every change.
const said = ref('');
/** Saving was in trouble, and nobody has said yet that it is over. */
let troubled = false;
function speak() {
    const { saving } = session;
    if (!calm.value) said.value = sign.value;
    else if (!troubled) said.value = '';
    else if (saving === 'saved') said.value = s('again');
    if (trouble.value) troubled = true;
    else if (saving === 'saved') troubled = false;
}
watch([calm, sign, () => session.saving], () => {
    speak();
    if (calm.value || session.saving === 'conflict') open.value = false;
});
// Trouble that was there before this part of the page. A screen reader speaks only of what changes afterwards.
onMounted(() => void nextTick(speak));

const root = useTemplateRef<HTMLElement>('root');
watch(open, async (on) => {
    if (on) return;
    if (lost.value) session.heard();
    // The button that had opened it can be gone with the trouble.
    await nextTick();
    if (document.activeElement === document.body) root.value?.focus();
});
</script>

<template>
    <div ref="root" class="save-state" tabindex="-1">
        <Button
            v-if="!calm"
            kind="text"
            :class="trouble ? 'save-trouble' : 'save-unchecked'"
            :icon="trouble ? ICONS[session.saving] : iconWarning"
            :aria-label="s('why', { state: sign })"
            aria-haspopup="dialog"
            @click="tell"
        >
            {{ sign }}
        </Button>
        <span v-else class="save-calm"><Icon :icon="ICONS[session.saving]" size="s" />{{ text }}</span>
        <span class="ui-visually-hidden" role="status">{{ said }}</span>
        <Dialog v-if="lost" v-model:open="open" :title="sign">
            <div class="ui-stack">
                <p v-for="{ name, why, stays } in session.lost" :key="name">
                    {{ s('what_file_not_saved', { file: name }) }} {{ why }}
                    <template v-if="stays">{{ s('file_stays') }}</template>
                </p>
                <p class="ui-muted">{{ s('files_lost_text') }}</p>
            </div>
        </Dialog>
        <Dialog v-else-if="unchecked" v-model:open="open" :title="s('unchecked')">
            <div class="ui-stack">
                <p>{{ session.unchecked }}</p>
                <p class="ui-muted">{{ s('unchecked_text') }}</p>
            </div>
            <template #actions>
                <Button kind="filled" :busy="session.checking" @click="session.check()">{{
                    common('try_again')
                }}</Button>
            </template>
        </Dialog>
        <Dialog v-else v-model:open="open" :title="s('trouble')">
            <div class="ui-stack">
                <p>{{ session.refusal }}</p>
                <p class="ui-muted">
                    {{ s(session.saving === 'offline' ? 'trouble_offline' : 'trouble_refused') }}
                </p>
            </div>
            <template #actions>
                <Button kind="text" :busy="downloading" @click="download">{{ s('excel') }}</Button>
                <Button kind="filled" :busy="busy" @click="save">{{ s('trouble_try') }}</Button>
            </template>
        </Dialog>
    </div>
</template>

<style>
.save-state {
    outline: none;
    display: flex;
    align-items: center;
    min-inline-size: 0;
}

.save-calm {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
    padding-inline: var(--kds-space-8);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
}

.save-trouble.ui-button {
    color: var(--kds-color-error);
}

.save-unchecked.ui-button {
    color: var(--kds-color-warning);
}
</style>
