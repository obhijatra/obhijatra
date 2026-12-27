<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useAttrs } from 'vue';
import { common } from '@/lib/i18n/common';
import Anchor from './Anchor.vue';
import Icon from './Icon.vue';
import type { IconShape } from './icons/shape';
import Spinner from './Spinner.vue';

defineOptions({ inheritAttrs: false });

const props = withDefaults(
    defineProps<{
        /** One filled button per screen: the thing most people came to do. */
        kind?: 'filled' | 'tonal' | 'outlined' | 'text' | 'danger' | 'danger-text' | undefined;
        size?: 'm' | 'l' | undefined;
        icon?: IconShape | undefined;
        /** An icon after the label, for "Next" and for buttons that open a menu. */
        trailing?: IconShape | undefined;
        /** Something is running because of this button. It keeps its place and focus but does nothing. */
        busy?: boolean | undefined;
        disabled?: boolean | undefined;
        block?: boolean | undefined;
        type?: 'button' | 'submit' | 'reset' | undefined;
        /** Makes it a link to another page of the website. */
        to?: string | undefined;
        /** Makes it a link to a file or another website. */
        href?: string | undefined;
    }>(),
    { kind: 'outlined', size: 'm', type: 'button' },
);

const attrs = useAttrs();
const link = computed(() => props.to !== undefined || props.href !== undefined);

function hold(e: MouseEvent) {
    if (!props.busy) return;
    e.preventDefault();
    e.stopImmediatePropagation();
}
</script>

<template>
    <component
        :is="link ? Anchor : 'button'"
        :class="[
            'ui-button ui-press',
            `ui-button-${kind}`,
            {
                'ui-button-l': size === 'l',
                'ui-button-block': block,
                'ui-button-busy': busy,
                'ui-button-lead': icon,
            },
        ]"
        v-bind="link ? { to, href, ...attrs } : { type, disabled, onClickCapture: hold, ...attrs }"
        :aria-busy="busy || undefined"
        :aria-disabled="busy || undefined"
    >
        <Icon v-if="icon" :icon="icon" size="s" />
        <span class="ui-button-label"><slot /></span>
        <Icon v-if="trailing" :icon="trailing" size="s" />
        <span v-if="busy" class="ui-button-wait">
            <Spinner /><span class="ui-visually-hidden">{{ common('working') }}</span>
        </span>
    </component>
</template>

<style>
.ui-button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--kds-space-8);
    min-block-size: var(--ui-control);
    padding: var(--kds-space-4) 20px;
    border: var(--kds-size-border) solid transparent;
    border-radius: var(--kds-radius-full);
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-type-label-weight);
    line-height: var(--kds-type-label-line);
    text-align: center;
    text-decoration: none;
    user-select: none;
}

.ui-button-lead {
    padding-inline-start: var(--kds-space-16);
}

.ui-button-l {
    min-block-size: var(--kds-size-row-1);
    padding-inline: var(--kds-space-24);
    font-size: var(--kds-type-body-size);
}

.ui-button-block {
    display: flex;
    inline-size: 100%;
}

.ui-button-filled {
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
}

.ui-button-danger {
    background: var(--kds-color-error);
    color: var(--kds-color-on-error);
}

.ui-button-tonal {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
}

.ui-button-outlined {
    border-color: var(--kds-color-outline);
    color: var(--kds-color-primary);
}

.ui-button-text,
.ui-button-danger-text {
    padding-inline: var(--kds-space-12);
    color: var(--kds-color-primary);
}

.ui-button-danger-text {
    color: var(--kds-color-error);
}

.ui-button:disabled {
    opacity: 0.45;
    cursor: not-allowed;
}

.ui-button-busy {
    cursor: progress;
}

.ui-button-busy > :not(.ui-button-wait) {
    visibility: hidden;
}

.ui-button-wait {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
}

@media (forced-colors: active) {
    .ui-button {
        border-color: ButtonText;
    }
}
</style>
