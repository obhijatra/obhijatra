<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useTemplateRef, watch } from 'vue';
import { plainDigits } from '@/fill/typed';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import TextField from '@/ui/TextField.vue';
import type { Asked } from '../outbox';
import { refusalOf } from '../server';
import { solve } from '../state';
import { w, whyText } from '../words';

// A small sum that programs do not expect. Digits of either language are right.
const props = defineProps<{
    asked: Asked;
    /** No event, because this form has left the page by then, and Vue drops the events of such a part. */
    solved?: () => void;
}>();
const typed = ref('');
const wrong = ref('');
const other = ref('');
const busy = ref(false);
const field = useTemplateRef<{ focus(): void }>('field');
watch(
    () => props.asked.sum.ticket,
    () => (typed.value = ''),
);

async function go() {
    other.value = '';
    const number = plainDigits(typed.value).trim();
    wrong.value = /^\d{1,6}$/.test(number) ? '' : w('sum_needed');
    if (!wrong.value) {
        busy.value = true;
        try {
            await solve(props.asked, Number(number));
            props.solved?.();
            return;
        } catch (e) {
            const { code } = refusalOf(e);
            if (code === 'sum_wrong') wrong.value = whyText(code);
            else other.value = whyText(code);
        } finally {
            busy.value = false;
        }
    }
    field.value?.focus();
}
</script>

<template>
    <form class="f-sum" novalidate @submit.prevent="go">
        <div>
            <h2 class="ui-title">{{ w('sum_title') }}</h2>
            <p class="ui-muted">{{ w('sum_text') }}</p>
        </div>
        <Banner v-if="other" tone="error">{{ other }}</Banner>
        <TextField
            ref="field"
            v-model="typed"
            width="s"
            :label="w('sum_label', { a: asked.sum.a, b: asked.sum.b })"
            :error="wrong || undefined"
            inputmode="numeric"
            autocomplete="off"
            enterkeyhint="go"
            @update:model-value="wrong = ''"
        />
        <div>
            <Button kind="filled" size="l" type="submit" :busy="busy">{{ w('sum_go_on') }}</Button>
        </div>
    </form>
</template>
