<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { errorText } from '@/lib/i18n/errors';
import Banner from './Banner.vue';
import Button from './Button.vue';
import Dialog from './Dialog.vue';
import type { Question } from './dialogs';
import TextField from './TextField.vue';

// Pages call confirm() from dialogs.ts, which shows this.
const props = defineProps<Question>();
const emit = defineEmits<{ answer: [yes: boolean] }>();

const id = useId();
const open = ref(true);
const typed = ref('');
const typedError = ref<string>();
const busy = ref(false);
const failure = ref<string>();
const field = useTemplateRef<{ focus(): void }>('field');
const matches = computed(
    () => !props.type || typed.value.trim().normalize('NFC') === props.type.trim().normalize('NFC'),
);

async function yes() {
    if (busy.value) return;
    if (!matches.value) {
        typedError.value = common('type_mismatch');
        field.value?.focus();
        return;
    }
    if (props.work) {
        busy.value = true;
        failure.value = undefined;
        try {
            await props.work();
        } catch (e) {
            failure.value = errorText(e);
            return;
        } finally {
            busy.value = false;
        }
    }
    finish(true);
}

let answered = false;

function finish(answer: boolean) {
    if (answered) return;
    answered = true;
    open.value = false;
    emit('answer', answer);
}
</script>

<template>
    <Dialog
        :open="open"
        :title="title"
        :size="type ? 'm' : 's'"
        alert
        :firm="busy"
        :describedby="text ? id : undefined"
        @update:open="finish(false)"
    >
        <form :id="`${id}-form`" class="ui-stack" novalidate @submit.prevent="yes">
            <p v-if="text" :id="id" class="ui-muted">{{ text }}</p>
            <TextField
                v-if="type"
                ref="field"
                v-model="typed"
                autofocus
                autocomplete="off"
                :label="common('type_to_confirm', { text: type })"
                :error="typedError"
                @input="typedError = undefined"
            />
            <Banner v-if="failure" tone="error">{{ failure }}</Banner>
        </form>
        <template #actions>
            <Button kind="text" :disabled="busy" :autofocus="type ? undefined : true" @click="finish(false)">
                {{ common('cancel') }}
            </Button>
            <Button :kind="danger ? 'danger' : 'filled'" type="submit" :form="`${id}-form`" :busy="busy">
                {{ confirm }}
            </Button>
        </template>
    </Dialog>
</template>
