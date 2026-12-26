<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatBytes } from '@/lib/i18n/format';
import Button from './Button.vue';
import Field from './Field.vue';
import type { FieldProps } from './field';
import { iconUploadFile } from './icons/icons';

const props = defineProps<
    FieldProps & {
        /** Endings and types allowed, as in <input accept>: ".xlsx,.xls,text/csv". */
        accept?: string | undefined;
        multiple?: boolean | undefined;
        /** The largest file allowed, in bytes. */
        maxBytes?: number | undefined;
        disabled?: boolean | undefined;
        busy?: boolean | undefined;
    }
>();
const emit = defineEmits<{ files: [files: File[]] }>();

const input = useTemplateRef<HTMLInputElement>('input');
const over = ref(false);
const refused = ref<string | null>(null);
const shownError = computed(() => props.error ?? refused.value ?? undefined);
let depth = 0;

/** A dropped file does not pass through the browser's own check of `accept`. */
function accepted(file: File): boolean {
    if (!props.accept) return true;
    const name = file.name.toLowerCase();
    return props.accept.split(',').some((a) => {
        const rule = a.trim().toLowerCase();
        if (rule.startsWith('.')) return name.endsWith(rule);
        if (rule.endsWith('/*')) return file.type.startsWith(rule.slice(0, -1));
        return file.type === rule;
    });
}

function take(list: FileList | null | undefined) {
    const files = [...(list ?? [])];
    refused.value = null;
    if (!files.length || props.disabled || props.busy) return;
    const wrong = files.find((f) => !accepted(f));
    const big = files.find((f) => props.maxBytes !== undefined && f.size > props.maxBytes);
    if (!props.multiple && files.length > 1) refused.value = common('file_one_only');
    else if (wrong) refused.value = common('file_wrong_kind', { name: wrong.name });
    else if (big)
        refused.value = common('file_too_big', { name: big.name, size: formatBytes(props.maxBytes!) });
    else emit('files', files);
}

function chosen(e: Event) {
    const el = e.target as HTMLInputElement;
    take(el.files);
    // Choosing the same file again, after correcting it, must count as a change.
    el.value = '';
}

function dropped(e: DragEvent) {
    depth = 0;
    over.value = false;
    take(e.dataTransfer?.files);
}
</script>

<template>
    <Field v-slot="{ attrs }" v-bind="{ label, hint, required, optional, hideLabel }" :error="shownError">
        <div
            :class="['ui-drop', { 'ui-drop-over': over && !disabled, 'ui-drop-off': disabled }]"
            @dragenter.prevent="((depth += 1), (over = true))"
            @dragleave="((depth -= 1), (over = depth > 0))"
            @dragover.prevent
            @drop.prevent="dropped"
        >
            <!-- Kept out of the tab order: the button does the same and looks like one. -->
            <input
                ref="input"
                class="ui-visually-hidden"
                type="file"
                tabindex="-1"
                :accept="accept"
                :multiple="multiple"
                :disabled="disabled"
                v-bind="attrs"
                @change="chosen"
            />
            <Button
                kind="tonal"
                :icon="iconUploadFile"
                :disabled="disabled"
                :busy="busy"
                :aria-describedby="attrs['aria-describedby']"
                @click="input?.click()"
            >
                {{ multiple ? common('files_choose') : common('file_choose') }}
            </Button>
            <span class="ui-drop-text">{{ multiple ? common('files_drop') : common('file_drop') }}</span>
        </div>
    </Field>
</template>

<style>
.ui-drop {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8) var(--kds-space-16);
    padding: var(--kds-space-16);
    border: var(--kds-size-border) dashed var(--kds-color-outline);
    border-radius: var(--kds-radius-m);
}

.ui-drop-over {
    border-style: solid;
    border-color: var(--kds-color-primary);
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
}

.ui-drop-text {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
}

.ui-drop-over > .ui-drop-text {
    color: inherit;
}

.ui-field-wrong .ui-drop {
    border-color: var(--kds-color-error);
}

/* A finger cannot drag a file onto a phone's page. */
@media (pointer: coarse) {
    .ui-drop {
        padding: 0;
        border: 0;
    }

    .ui-drop-text {
        display: none;
    }
}
</style>
