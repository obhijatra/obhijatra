<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, ref, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import IconButton from './IconButton.vue';
import { iconClose, iconSearch } from './icons/icons';
import './styles/box.css';

defineOptions({ inheritAttrs: false });

// The model changes a moment after the last key, so that a list on the server is not asked for
// every letter; Enter, the clear button and leaving the field do not wait.
const props = withDefaults(
    defineProps<{ label: string; placeholder?: string | undefined; wait?: number | undefined }>(),
    {
        wait: 250,
    },
);
const model = defineModel<string>({ default: '' });

const text = ref(model.value);
const input = useTemplateRef<HTMLInputElement>('input');
let timer: ReturnType<typeof setTimeout> | undefined;

watch(model, (v) => {
    if (v !== text.value.trim()) text.value = v;
});

function send() {
    clearTimeout(timer);
    model.value = text.value.trim();
}

function typed(e: Event) {
    text.value = (e.target as HTMLInputElement).value;
    clearTimeout(timer);
    // Letters still being put together by a Bangla or other keyboard are not a search yet.
    if (!(e as InputEvent).isComposing) timer = setTimeout(send, props.wait);
}

function clear() {
    text.value = '';
    send();
    input.value?.focus();
}

function escape(e: KeyboardEvent) {
    if (!text.value || e.isComposing) return;
    e.preventDefault();
    e.stopPropagation();
    clear();
}

onBeforeUnmount(() => clearTimeout(timer));
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <span class="ui-box ui-search">
        <Icon :icon="iconSearch" />
        <input
            ref="input"
            type="search"
            enterkeyhint="search"
            autocomplete="off"
            :aria-label="label"
            :placeholder="placeholder ?? label"
            :value="text"
            v-bind="$attrs"
            @input="typed"
            @compositionend="typed"
            @change="send"
            @keydown.enter="send"
            @keydown.esc="escape"
        />
        <IconButton v-if="text" :icon="iconClose" :label="common('clear')" small @click="clear" />
    </span>
</template>

<style>
.ui-search {
    min-block-size: var(--ui-control);
}

.ui-search > input[type='search'] {
    min-block-size: calc(var(--ui-control) - 2 * var(--kds-size-border));
    padding-block: var(--kds-space-4);
}

.ui-search > input::-webkit-search-cancel-button {
    display: none;
}

.ui-search > .ui-tooltip-host > .ui-icon-button {
    margin-inline-end: var(--kds-space-4);
}
</style>
