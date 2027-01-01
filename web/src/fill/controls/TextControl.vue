<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { composed } from '@/lib/search';
import IconButton from '@/ui/IconButton.vue';
import { iconOpenInNew, iconVisibility, iconVisibilityOff } from '@/ui/icons/icons';
import { useFill } from '../context';
import { type Reading, plainDigits } from '../typed';
import { t } from '../wording';
import { type ControlProps, useTyped } from './control';
import '@/ui/styles/box.css';

const props = defineProps<ControlProps<'text'>>();
const fill = useFill();
const appearance = computed(() => props.question.appearance);
const lines = computed(() => props.question.settings.rows ?? 4);

/** Telephone and card numbers: other digits become 0-9, the rest stays, and so does a 0 in front. */
function readDigits(text: string): Reading<string> {
    const s = plainDigits(text).trim();
    if (/\p{L}/u.test(s)) return { wrong: 'number_letters' };
    return { value: s === '' ? null : s };
}

function readText(text: string): Reading<string> {
    const s = composed(text);
    return { value: s.trim() === '' ? null : s };
}

/** The keys that the phone shows. */
const keys = computed(() => {
    const { numbers, keypad, url } = appearance.value;
    if (numbers) return keypad === 'phone' ? 'tel' : (keypad ?? 'numeric');
    return url ? 'url' : undefined;
});

const field = useTyped(
    () => props.question,
    (text) => (appearance.value.numbers ? readDigits(text) : readText(text)),
    (value) => value,
);
/** What is typed runs as its own letters do; an empty field begins where the form's words begin. */
const dir = computed(() => (field.text.value === '' ? fill.speech.value.dir : 'auto'));
const shown = ref(false);
const link = computed(() => {
    const value = props.question.value ?? '';
    return appearance.value.url && /^https?:\/\/\S+$/i.test(value) ? value : null;
});
</script>

<template>
    <textarea
        v-if="appearance.multiline || question.settings.rows"
        class="ui-box fill-area"
        :rows="lines"
        :value="field.text.value"
        :dir="dir"
        autocomplete="off"
        v-bind="attrs"
        @input="field.typing"
        @blur="field.leave"
    />
    <span v-else class="ui-box">
        <input
            class="fill-input"
            :type="appearance.masked && !shown ? 'password' : 'text'"
            :inputmode="keys"
            :autocapitalize="appearance.url || appearance.masked ? 'off' : undefined"
            :value="field.text.value"
            :dir="dir"
            autocomplete="off"
            enterkeyhint="next"
            v-bind="attrs"
            @input="field.typing"
            @blur="field.leave"
        />
        <IconButton
            v-if="appearance.masked"
            :icon="shown ? iconVisibilityOff : iconVisibility"
            :label="t(shown ? 'hide_typed' : 'show_typed')"
            @click="shown = !shown"
        />
        <IconButton
            v-if="link"
            :icon="iconOpenInNew"
            :label="t('open_link')"
            :href="link"
            target="_blank"
            rel="noopener noreferrer"
        />
    </span>
    <p v-if="appearance.external || appearance.printer" class="ui-field-note">
        {{ t(appearance.external ? 'other_app' : 'printer') }}
    </p>
</template>

<style>
.fill-input,
.fill-area {
    font-size: var(--kds-type-body-l-size);
}

.fill-area {
    display: block;
    padding: var(--kds-space-8) 14px;
    resize: vertical;
}

.fill-area:focus {
    border-color: var(--kds-color-focus-ring);
    outline: 2px solid var(--kds-color-focus-ring);
    outline-offset: 0;
}
</style>
