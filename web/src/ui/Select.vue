<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T extends string | number | null">
import { computed } from 'vue';
import Field from './Field.vue';
import type { FieldProps } from './field';
import Icon from './Icon.vue';
import { iconExpandMore } from './icons/icons';
import type { Option } from './options';

defineOptions({ inheritAttrs: false });

// The browser's own list, on purpose: phones show their large picker, and it works with every
// keyboard and screen reader. For long lists or searching use Combobox.
const props = defineProps<
    FieldProps & {
        options: readonly Option<T>[];
        /** Shown while nothing is chosen. */
        placeholder?: string | undefined;
        disabled?: boolean | undefined;
        width?: 'xs' | 's' | 'm' | undefined;
    }
>();
const model = defineModel<T | undefined>();

const groups = computed(() => {
    const all = new Map<string, Option<T>[]>();
    for (const o of props.options) {
        const g = o.group ?? '';
        const list = all.get(g);
        if (list) list.push(o);
        else all.set(g, [o]);
    }
    return [...all];
});
</script>

<template>
    <Field
        v-slot="{ attrs }"
        v-bind="{ label, hint, error, required, optional, hideLabel }"
        :control-id="$attrs.id as string | undefined"
    >
        <span :class="['ui-box', width && `ui-box-${width}`, { 'ui-box-off': disabled }]">
            <select v-model="model" :disabled="disabled" class="ui-select" v-bind="{ ...$attrs, ...attrs }">
                <option v-if="placeholder" :value="model === null ? null : undefined" disabled>
                    {{ placeholder }}
                </option>
                <template v-for="[group, options] in groups" :key="group">
                    <optgroup v-if="group" :label="group">
                        <option
                            v-for="o in options"
                            :key="String(o.value)"
                            :value="o.value"
                            :disabled="o.disabled"
                        >
                            {{ o.label }}
                        </option>
                    </optgroup>
                    <template v-else>
                        <option
                            v-for="o in options"
                            :key="String(o.value)"
                            :value="o.value"
                            :disabled="o.disabled"
                        >
                            {{ o.label }}
                        </option>
                    </template>
                </template>
            </select>
            <Icon :icon="iconExpandMore" class="ui-select-arrow" />
        </span>
    </Field>
</template>

<style>
/* Named twice, or the padding that box.css gives every field wins and long text runs under the arrow. */
.ui-box > .ui-select.ui-select {
    padding-inline-end: 44px;
    /* WebKit cuts a long text off, and still counts all of it in the width of the page. */
    overflow: clip;
    text-overflow: ellipsis;
    cursor: pointer;
}

.ui-select option,
.ui-select optgroup {
    background: var(--kds-color-surface-container);
    color: var(--kds-color-on-surface);
}

.ui-select-arrow {
    margin-inline-start: -36px;
    margin-inline-end: 12px;
    color: var(--kds-color-on-surface-variant);
    pointer-events: none;
}
</style>
