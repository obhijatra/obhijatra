<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import IconButton from './IconButton.vue';
import { iconCheckCircle, iconClose, iconError, iconInfo, iconWarning } from './icons/icons';
import type { IconShape } from './icons/shape';
import type { Tone } from './states';

// Something the person should know about this page or section. Errors are announced at once, the
// rest when the screen reader has finished speaking.
const props = withDefaults(
    defineProps<{
        tone?: Tone | undefined;
        heading?: string | undefined;
        icon?: IconShape | undefined;
        closable?: boolean | undefined;
    }>(),
    { tone: 'info' },
);
defineEmits<{ close: [] }>();
const icons: Record<Tone, IconShape> = {
    neutral: iconInfo,
    info: iconInfo,
    success: iconCheckCircle,
    warning: iconWarning,
    error: iconError,
};
const shown = computed(() => props.icon ?? icons[props.tone]);
</script>

<template>
    <div :class="['ui-banner', `ui-banner-${tone}`]" :role="tone === 'error' ? 'alert' : 'status'">
        <Icon :icon="shown" />
        <div class="ui-banner-text">
            <p v-if="heading" class="ui-banner-heading">{{ heading }}</p>
            <div><slot /></div>
            <div v-if="$slots.actions" class="ui-banner-actions"><slot name="actions" /></div>
        </div>
        <IconButton
            v-if="closable"
            small
            :icon="iconClose"
            :label="common('dismiss')"
            @click="$emit('close')"
        />
    </div>
</template>

<style>
.ui-banner {
    display: flex;
    align-items: flex-start;
    gap: var(--kds-space-12);
    padding: var(--kds-space-12) var(--kds-space-16);
    border: 1px solid transparent;
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
    color: var(--kds-color-on-surface);
}

/* Only what needs doing something about gets a coloured ground; the rest has a coloured icon. */
.ui-banner-info > .ui-icon {
    color: var(--kds-color-primary);
}

.ui-banner-success > .ui-icon {
    color: var(--kds-color-success);
}

.ui-banner-warning {
    background: var(--kds-color-tint-warning);
    color: var(--kds-color-on-tint-warning);
}

.ui-banner-error {
    background: var(--kds-color-tint-error);
    color: var(--kds-color-on-tint-error);
}

[data-kds-scheme$='-hc'] .ui-banner {
    border: 2px solid var(--kds-color-outline);
    background: var(--kds-color-surface);
    color: var(--kds-color-on-surface);
}

[data-kds-scheme$='-hc'] .ui-banner-warning {
    border-color: var(--kds-color-warning);
}

[data-kds-scheme$='-hc'] .ui-banner-error {
    border-color: var(--kds-color-error);
}

.ui-banner-text {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 2px;
    min-inline-size: 0;
}

.ui-banner-heading {
    font-weight: var(--kds-weight-strong);
}

.ui-banner-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-4);
    margin-block: var(--kds-space-4) -4px;
    margin-inline-start: calc(-1 * (var(--kds-space-12) + var(--kds-size-border)));
}

.ui-banner-actions > .ui-button-text,
.ui-banner a {
    color: inherit;
}

.ui-banner-info .ui-banner-actions > .ui-button-text,
.ui-banner-success .ui-banner-actions > .ui-button-text,
.ui-banner-neutral .ui-banner-actions > .ui-button-text {
    color: var(--kds-color-primary);
}

/* Grounds are not printed. */
@media print {
    .ui-banner {
        border-color: currentColor;
    }

    .ui-banner-actions {
        display: none;
    }
}
</style>
