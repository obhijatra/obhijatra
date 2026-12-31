<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useAttrs } from 'vue';
import { formatNumber } from '@/lib/i18n/format';
import Anchor from './Anchor.vue';
import Badge from './Badge.vue';
import Icon from './Icon.vue';
import type { IconShape } from './icons/shape';
import Tooltip from './Tooltip.vue';

defineOptions({ inheritAttrs: false });

const props = withDefaults(
    defineProps<{
        icon: IconShape;
        /** What the button does. Screen readers say it; it shows as a tooltip for everyone else. */
        label: string;
        kind?: 'plain' | 'tonal' | 'filled' | 'outlined' | undefined;
        /** For a button that stays on or off. */
        pressed?: boolean | undefined;
        disabled?: boolean | undefined;
        /** Takes less room where a row of small tools needs it; fingers still get the full size. */
        small?: boolean | undefined;
        badge?: number | undefined;
        to?: string | undefined;
        href?: string | undefined;
    }>(),
    // Without this Vue makes a missing boolean false, and every button would be announced as "off".
    { pressed: undefined },
);

const attrs = useAttrs();
const name = computed(() => (props.badge ? `${props.label}, ${formatNumber(props.badge)}` : props.label));
const link = computed(() => props.to !== undefined || props.href !== undefined);
</script>

<template>
    <Tooltip :text="label" repeats-name>
        <component
            :is="link ? Anchor : 'button'"
            :class="[
                'ui-icon-button ui-press',
                `ui-icon-button-${kind ?? 'plain'}`,
                { 'ui-icon-button-small': small },
            ]"
            :aria-label="name"
            :aria-pressed="pressed"
            v-bind="link ? { to, href, ...attrs } : { type: 'button', disabled, ...attrs }"
        >
            <Icon :icon="icon" :filled="pressed" />
            <Badge v-if="badge" :count="badge" class="ui-icon-button-badge" />
        </component>
    </Tooltip>
</template>

<style>
.ui-icon-button {
    display: inline-grid;
    flex: none;
    place-items: center;
    inline-size: var(--ui-control);
    block-size: var(--ui-control);
    border: var(--kds-size-border) solid transparent;
    border-radius: var(--kds-radius-full);
    color: var(--kds-color-on-surface-variant);
}

.ui-icon-button-outlined {
    border-color: var(--kds-color-outline);
}

.ui-icon-button-tonal,
.ui-icon-button[aria-pressed='true'] {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
}

.ui-icon-button-filled {
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
}

.ui-icon-button:disabled {
    opacity: 0.45;
    cursor: not-allowed;
}

.ui-icon-button-badge {
    position: absolute;
    box-shadow: 0 0 0 2px var(--kds-color-surface);
    inset-block-start: 0;
    inset-inline-end: 0;
}

@media (pointer: fine) {
    .ui-icon-button-small {
        inline-size: 32px;
        block-size: 32px;
    }

    .ui-icon-button-small .ui-icon {
        inline-size: 1.25rem;
        block-size: 1.25rem;
    }
}
</style>
