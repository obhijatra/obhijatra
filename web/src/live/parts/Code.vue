<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import TextField from '@/ui/TextField.vue';
import { ApiError } from '@/lib/api/client';
import { plainCode, spacedCode } from '@/polls/room';
import { w } from '@/polls/words';
import { live } from '../state';
import { liveErrorText } from '../wording';

// For whoever comes without a link or a QR code.
const code = ref(spacedCode(live.code));
const wrong = ref<string>();
const field = useTemplateRef<InstanceType<typeof TextField>>('field');

const unknown = () => live.problem instanceof ApiError && live.problem.code === 'not_found';
if (live.problem && unknown()) wrong.value = w('code_unknown');
onMounted(() => field.value?.focus());

function go() {
    const plain = plainCode(code.value);
    if (!plain) {
        wrong.value = w('code_needed');
        field.value?.focus();
    }
    // The address has the code, so that loading the page again leads back to it.
    else if (location.hash.slice(1) === encodeURIComponent(plain)) dispatchEvent(new Event('hashchange'));
    else location.hash = encodeURIComponent(plain);
}
</script>

<template>
    <form class="p-door" novalidate @submit.prevent="go">
        <h1>{{ w('join_title') }}</h1>
        <Banner v-if="live.problem && !unknown()" tone="error">{{ liveErrorText(live.problem) }}</Banner>
        <TextField
            ref="field"
            v-model="code"
            class="p-code"
            :label="w('code')"
            :hint="w('code_hint')"
            :error="wrong"
            autocomplete="off"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            enterkeyhint="go"
            maxlength="40"
            code
            @input="wrong = undefined"
        />
        <Button kind="filled" size="l" block type="submit" :busy="live.busy">{{ w('go_on') }}</Button>
    </form>
</template>
