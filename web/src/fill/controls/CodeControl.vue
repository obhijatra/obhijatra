<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { lazily } from '@/lib/lazily';
import { composed } from '@/lib/search';
import Button from '@/ui/Button.vue';
import { iconQrCodeScanner } from '@/ui/icons/icons';
import { useFill } from '../context';
import { t } from '../wording';
import { type ControlProps, useTyped } from './control';
import '@/ui/styles/box.css';

const ScannerDialog = lazily(() => import('./ScannerDialog.vue'));

// The text of a barcode or QR code: scanned, or typed when the code is damaged.
const props = defineProps<ControlProps<'barcode'>>();
const fill = useFill();
const scanning = ref(false);
const field = useTyped(
    () => props.question,
    (text) => ({ value: text.trim() === '' ? null : composed(text).trim() }),
    (value) => value,
);
</script>

<template>
    <div class="fill-code">
        <Button
            :kind="question.value ? 'outlined' : 'tonal'"
            size="l"
            block
            :icon="iconQrCodeScanner"
            @click="scanning = true"
        >
            {{ t(question.value ? 'scan_again' : 'scan') }}
        </Button>
        <p v-if="question.appearance.hidden && question.value" role="status">{{ t('scanned') }}</p>
        <div v-if="!question.appearance.hidden">
            <p class="ui-field-note fill-code-or">{{ t('scan_or_type') }}</p>
            <span class="ui-box">
                <input
                    class="fill-input"
                    type="text"
                    autocomplete="off"
                    autocapitalize="off"
                    spellcheck="false"
                    enterkeyhint="next"
                    :value="field.text.value"
                    v-bind="attrs"
                    @input="field.typing"
                    @blur="field.leave"
                />
            </span>
        </div>
        <ScannerDialog
            v-if="scanning"
            v-model:open="scanning"
            :front="question.appearance.capture === 'front'"
            @read="fill.give(question, $event)"
        />
    </div>
</template>

<style>
.fill-code {
    display: grid;
    gap: var(--kds-space-12);
}

.fill-code-or {
    margin-block: 0 6px;
}
</style>
