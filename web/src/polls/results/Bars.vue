<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { formatNumber, formatPercent } from '@/lib/i18n/format';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle } from '@/ui/icons/icons';
import { pictureUrl } from '../room';
import { theirs, w } from '../words';

export interface Bar {
    id: string;
    text: string;
    picture?: string | undefined;
    value: number;
    /** From 0 to 1: how long the bar is. */
    share: number;
    /** Before the name: its place. */
    place?: number | undefined;
    correct?: boolean | undefined;
    mine?: boolean | undefined;
}

// One bar for each option, with its name and its number. The text says everything; the bar only shows it.
defineProps<{
    bars: readonly Bar[];
    figures: 'percent' | 'count' | 'points';
    /** The solution is shown: the right options stand out, the others step back. */
    revealed?: boolean | undefined;
}>();
</script>

<template>
    <TransitionGroup
        tag="ul"
        name="l-bar"
        :class="['l-bars', { 'l-bars-two': bars.length > 8, 'l-bars-three': bars.length > 16 }]"
        :style="{ '--half': Math.ceil(bars.length / 2), '--third': Math.ceil(bars.length / 3) }"
    >
        <li
            v-for="b in bars"
            :key="b.id"
            :class="['l-bar', { 'l-bar-right': revealed && b.correct, 'l-bar-back': revealed && !b.correct }]"
        >
            <img v-if="b.picture" class="l-bar-picture" :src="pictureUrl(b.picture)" alt="" />
            <div class="l-bar-body">
                <p class="l-bar-line">
                    <span class="l-bar-name">
                        <span v-if="b.place" class="ui-num ui-muted">{{ formatNumber(b.place) }}.</span>
                        <bdi :lang="theirs">{{ b.text }}</bdi>
                        <Icon
                            v-if="revealed && b.correct"
                            :icon="iconCheckCircle"
                            :label="w('correct')"
                            size="s"
                        />
                        <span v-if="b.mine" class="l-bar-mine">{{ w('your_choice') }}</span>
                    </span>
                    <span class="l-bar-number ui-num">
                        <template v-if="figures === 'percent'"
                            ><strong>{{ formatPercent(b.share) }}</strong>
                            <span class="ui-muted">{{ w('votes_n', { n: b.value }) }}</span></template
                        >
                        <strong v-else-if="figures === 'count'">{{ w('votes_n', { n: b.value }) }}</strong>
                        <strong v-else>{{ formatNumber(b.value) }}</strong>
                    </span>
                </p>
                <div class="l-bar-track" aria-hidden="true">
                    <div class="l-bar-fill" :style="{ inlineSize: `${b.share * 100}%` }" />
                </div>
            </div>
        </li>
    </TransitionGroup>
</template>

<style>
.l-bars {
    display: grid;
    gap: var(--kds-space-16);
}

.l-bar {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
}

.l-bar-move {
    transition: transform var(--kds-motion-spatial-slow) var(--kds-ease-standard);
}

.l-bar-picture {
    flex: none;
    inline-size: 3.5rem;
    block-size: 3.5rem;
    border-radius: var(--kds-radius-s);
    object-fit: cover;
}

.l-bar-body {
    flex: 1;
    min-inline-size: 0;
}

.l-bar-line {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0 var(--kds-space-16);
    margin-block-end: var(--kds-space-4);
}

.l-bar-name {
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.l-bar-mine {
    display: inline-block;
    margin-inline-start: var(--kds-space-8);
    padding-inline: var(--kds-space-8);
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
    white-space: nowrap;
}

.l-bar-number {
    display: flex;
    flex: none;
    align-items: baseline;
    gap: var(--kds-space-8);
    margin-inline-start: auto;
    text-align: end;
}

.l-bar-track {
    overflow: hidden;
    block-size: 0.75rem;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-surface-container);
    print-color-adjust: exact;
}

.l-bar-fill {
    block-size: 100%;
    border-radius: inherit;
    background: var(--kds-color-primary);
    transition: inline-size var(--kds-motion-spatial-slow) var(--kds-ease-standard);
    print-color-adjust: exact;
}

.l-bar-right .l-bar-name {
    font-weight: var(--kds-weight-strong);
}

.l-bar-right .l-bar-name > .ui-icon {
    margin-block-start: -0.15em;
    margin-inline-start: var(--kds-space-4);
    color: var(--kds-color-success);
}

.l-bar-right .l-bar-fill {
    background: var(--kds-color-success);
}

.l-bar-back .l-bar-fill {
    background: var(--kds-color-outline);
}

@media (forced-colors: active) {
    .l-bar-track {
        border: 1px solid CanvasText;
    }

    .l-bar-fill {
        background: Highlight;
        forced-color-adjust: none;
    }
}
</style>
