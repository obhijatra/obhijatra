<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted, ref, shallowRef, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconUploadFile } from '@/ui/icons/icons';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { useSubmit } from '../../form';
import { readRecipient } from '../../keyfile';
import { k, keyProblem } from '../../parts/keys';
import { f } from './words';

// Adds somebody who made a key on their own computer and sent its public part. Whoever carried the
// message could have changed it, so its fingerprint is compared with the one the holder sees.
const emit = defineEmits<{
    add: [holder: { recipient: string; fingerprint: string; name: string }];
    stop: [];
}>();
const first = useTemplateRef('first');
onMounted(() => first.value?.focus());

const name = ref('');
const text = ref('');
const same = ref(false);
const key = shallowRef<{ recipient: string; fingerprint: string } | null>(null);

const form = useSubmit(
    ['name', 'recipient'],
    async () => {
        if (!key.value) {
            try {
                key.value = await readRecipient(text.value);
            } catch (e) {
                wrong.value = keyProblem(e);
            }
            return;
        }
        emit('add', { ...key.value, name: name.value.trim() });
    },
    () => ({
        name: name.value.trim() ? undefined : k('holder_empty'),
        same: key.value && !same.value ? f('same_first') : undefined,
    }),
);
const wrong = ref<string>();
// The holder can have sent the text itself, or the file from the page about keys.
const input = useTemplateRef('input');
async function fromFile() {
    const file = input.value!.files?.[0];
    input.value!.value = '';
    if (!file) return;
    text.value = (await file.slice(0, 20_000).text()).trim();
    changed();
}
function changed() {
    key.value = null;
    same.value = false;
    wrong.value = undefined;
}
</script>

<template>
    <form class="ui-stack-l" novalidate @submit.prevent="form.submit">
        <p>{{ f('holder_known_text') }}</p>
        <TextField ref="first" v-model="name" :label="k('holder')" :error="form.errors['name']" />
        <TextArea
            v-model="text"
            :rows="3"
            :label="k('public')"
            :hint="k('public_hint')"
            :error="wrong"
            spellcheck="false"
            @update:model-value="changed"
        />
        <div v-if="!text">
            <input ref="input" type="file" accept=".txt" hidden @change="fromFile" />
            <Button kind="text" class="c-flush" :icon="iconUploadFile" @click="input!.click()">
                {{ common('file_choose') }}
            </Button>
        </div>
        <template v-if="key">
            <div class="ui-stack-s">
                <p class="ui-muted">{{ k('fingerprint') }}</p>
                <CodeText :text="key.fingerprint" :label="k('fingerprint')" large />
                <p>{{ f('same_text', { name: name.trim() || k('holder') }) }}</p>
            </div>
            <Checkbox v-model="same" :label="f('same')" :error="form.errors['same']" />
        </template>
        <div class="c-form-actions">
            <Button kind="tonal" type="submit" :busy="form.busy">{{
                f(key ? 'holder_add' : 'key_check')
            }}</Button>
            <Button kind="text" @click="emit('stop')">{{ k('make_not') }}</Button>
        </div>
    </form>
</template>
