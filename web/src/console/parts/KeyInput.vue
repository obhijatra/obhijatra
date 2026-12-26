<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import FileDrop from '@/ui/FileDrop.vue';
import TextArea from '@/ui/TextArea.vue';
import { type KeyPair, readKey } from '../keyfile';
import { k, keyProblem } from './keys';

// Takes a key from its file, or as somebody types it from the recovery page. It stays in this page.
defineProps<{ label: string; hint?: string | undefined }>();
const emit = defineEmits<{
    key: [key: KeyPair];
    /** Another one is being read: what was said about the last one holds no more. */
    clear: [];
}>();

const area = useTemplateRef('area');
const typing = ref(false);
async function type() {
    typing.value = true;
    await nextTick();
    area.value?.focus();
}

const text = ref('');
const wrongFile = ref<string>();
const wrongText = ref<string>();

function clear() {
    wrongFile.value = wrongText.value = undefined;
    emit('clear');
}

async function fromFile([file]: File[]) {
    clear();
    try {
        // A key file is tiny. Nobody wants to wait for a video that was chosen by mistake.
        emit('key', await readKey(await file!.slice(0, 20_000).text()));
    } catch (e) {
        wrongFile.value = keyProblem(e);
    }
}

async function fromText() {
    clear();
    try {
        emit('key', await readKey(text.value));
        text.value = '';
    } catch (e) {
        wrongText.value = keyProblem(e);
    }
}
</script>

<template>
    <div class="ui-stack">
        <FileDrop :label="label" :hint="hint" :error="wrongFile" @files="fromFile" />
        <form v-if="typing" class="ui-stack" novalidate @submit.prevent="fromText">
            <TextArea
                v-model="text"
                ref="area"
                :rows="3"
                :label="k('type')"
                :hint="k('type_hint')"
                :error="wrongText"
                autocomplete="off"
                autocapitalize="characters"
                spellcheck="false"
            />
            <div>
                <Button type="submit">{{ k('type_do') }}</Button>
            </div>
        </form>
        <div v-else>
            <Button kind="text" class="c-flush" @click="type">{{ k('type_instead') }}</Button>
        </div>
    </div>
</template>
