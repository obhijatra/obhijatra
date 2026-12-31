<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveContent, LiveTotals } from '@/lib/api/types.gen';
import { formatNumber, formatPercent } from '@/lib/i18n/format';
import Icon from '@/ui/Icon.vue';
import { iconStar } from '@/ui/icons/icons';
import Face from '../Face.vue';
import { theirs, w } from '../words';

// The average of a rating, and a column for each step.
const props = defineProps<{ content: LiveContent; totals: LiveTotals; mine?: number | undefined }>();
const steps = computed(() => props.content.steps ?? 5);
const most = computed(() => Math.max(1, ...Object.values(props.totals.votes ?? {})));
const columns = computed(() =>
    Array.from({ length: steps.value }, (_, i) => {
        const n = props.totals.votes?.[i + 1] ?? 0;
        return { step: i + 1, n, tall: n / most.value, share: n / (props.totals.people || 1) };
    }),
);
</script>

<template>
    <div class="l-rated">
        <p class="l-rated-mean">
            <strong class="ui-num">{{
                formatNumber(totals.mean ?? 0, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
            }}</strong>
            <span class="ui-muted">{{ w('mean_of', { n: steps }) }}</span>
        </p>
        <ul :class="['l-columns', { 'l-columns-many': steps > 6 }]" :style="{ '--steps': steps }">
            <li v-for="c in columns" :key="c.step" class="l-column">
                <span class="l-column-n ui-num" aria-hidden="true">{{ formatPercent(c.share) }}</span>
                <span class="l-column-track" aria-hidden="true"
                    ><span class="l-column-fill" :style="{ '--tall': `${c.tall * 100}%` }"
                /></span>
                <span :class="['l-column-step', { 'l-column-mine': c.step === mine }]" aria-hidden="true">
                    <Face v-if="content.look === 'faces'" :mood="(c.step - 1) / (steps - 1)" />
                    <template v-else
                        ><span class="ui-num">{{ formatNumber(c.step) }}</span
                        ><Icon v-if="content.look !== 'numbers'" :icon="iconStar" size="s" filled
                    /></template>
                </span>
                <span class="ui-visually-hidden">{{
                    w('step_votes', { step: c.step, n: c.n, share: formatPercent(c.share) })
                }}</span>
            </li>
        </ul>
        <p v-if="content.low || content.high" :class="['l-ends', { 'l-ends-many': steps > 6 }]">
            <span
                ><span class="l-ends-step ui-num" aria-hidden="true">{{ formatNumber(1) }} – </span
                ><bdi :lang="theirs">{{ content.low }}</bdi></span
            ><span
                ><span class="l-ends-step ui-num" aria-hidden="true">{{ formatNumber(steps) }} – </span
                ><bdi :lang="theirs">{{ content.high }}</bdi></span
            >
        </p>
    </div>
</template>

<style>
.l-rated {
    display: grid;
    gap: var(--kds-space-12);
}

.l-rated-mean {
    display: flex;
    align-items: baseline;
    gap: var(--kds-space-8);
}

.l-rated-mean > strong {
    font-size: var(--kds-type-display-size);
    line-height: 1.1;
}

.l-columns {
    display: grid;
    grid-template-columns: repeat(var(--steps), minmax(0, 1fr));
    gap: clamp(2px, 1.5vw, var(--kds-space-16));
}

.l-column {
    display: grid;
    grid-template-rows: auto 8rem auto;
    justify-items: center;
    gap: var(--kds-space-4);
}

.l-column-n {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.l-column-track {
    display: flex;
    align-items: flex-end;
    inline-size: 100%;
    max-inline-size: 4rem;
    border-block-end: var(--kds-size-border) solid var(--kds-color-outline-variant);
}

.l-column-fill {
    block-size: var(--tall);
    inline-size: 100%;
    border-start-start-radius: var(--kds-radius-xs);
    border-start-end-radius: var(--kds-radius-xs);
    background: var(--kds-color-primary);
    transition: block-size var(--kds-motion-spatial-slow) var(--kds-ease-standard);
    print-color-adjust: exact;
}

.l-column-step {
    display: flex;
    align-items: center;
    gap: 1px;
    padding-inline: var(--kds-space-8);
    border-radius: var(--kds-radius-full);
}

.l-column-step > .ui-icon {
    inline-size: 0.9rem;
    block-size: 0.9rem;
}

.l-column-step > .l-face {
    inline-size: 1.75rem;
    block-size: 1.75rem;
}

.l-column-mine {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
    font-weight: var(--kds-weight-strong);
}

.l-ends-step {
    display: none;
}

.l-ends {
    display: flex;
    justify-content: space-between;
    gap: var(--kds-space-16);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

/* On a phone ten columns are narrower than what stands above and below them: then one row for each step. */
@media (max-width: 40em) {
    .l-columns-many {
        grid-template-columns: minmax(0, 1fr);
        gap: var(--kds-space-4);
    }

    .l-columns-many > .l-column {
        grid-template: auto / 3.75em minmax(0, 1fr) 3.25em;
        align-items: center;
        gap: var(--kds-space-8);
    }

    .l-columns-many .l-column-step {
        order: -2;
        justify-self: start;
        white-space: nowrap;
    }

    .l-columns-many .l-column-track {
        order: -1;
        block-size: 0.75rem;
        max-inline-size: none;
        border: 0;
        border-radius: var(--kds-radius-full);
        background: var(--kds-color-surface-container);
    }

    .l-columns-many .l-column-n {
        justify-self: end;
    }

    .l-columns-many .l-column-fill {
        block-size: 100%;
        inline-size: var(--tall);
        border-radius: inherit;
        transition-property: inline-size;
    }

    .l-ends-many {
        display: block;
    }

    .l-ends-many > span {
        display: block;
    }

    .l-ends-many .l-ends-step {
        display: inline;
    }
}

@media (forced-colors: active) {
    .l-column-fill {
        background: Highlight;
        forced-color-adjust: none;
    }
}
</style>
