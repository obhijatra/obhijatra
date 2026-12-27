<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveWord } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n/format';
import { w } from '../words';

// The words that people wrote, the more often the larger. The list goes from the most frequent to the
// rarest, which is how a screen reader reads it; on screen the largest stand in the middle.
const props = defineProps<{
    words: readonly LiveWord[];
    /** The most words to show. */
    most?: number | undefined;
    /** Words are buttons, for hosts who want to take one out. */
    press?: string | undefined;
}>();
defineEmits<{ press: [word: LiveWord] }>();

const shown = computed(() => {
    const words = props.words.slice(0, props.most ?? 60);
    const [top, least] = [words[0]?.n ?? 1, words.at(-1)?.n ?? 1];
    return words.map((x, i) => {
        // By the area of the letters, so by the root; all the same size when all are as frequent.
        const weight =
            top === least ? 0.35 : (Math.sqrt(x.n) - Math.sqrt(least)) / (Math.sqrt(top) - Math.sqrt(least));
        return {
            ...x,
            tier: weight > 0.66 ? 'top' : weight > 0.2 ? 'mid' : 'low',
            style: { fontSize: `${(1 + weight * 2).toFixed(2)}em`, order: i % 2 ? i : -i },
        };
    });
});
</script>

<template>
    <ul class="l-cloud">
        <li v-for="x in shown" :key="x.text" :class="`l-cloud-${x.tier}`" :style="x.style">
            <button
                v-if="press"
                type="button"
                class="l-cloud-word ui-press"
                :aria-label="`${press}: ${x.text}, ${formatNumber(x.n)}`"
                @click="$emit('press', x)"
            >
                {{ x.text }}<span class="l-cloud-n ui-num">{{ formatNumber(x.n) }}</span>
            </button>
            <template v-else
                >{{ x.text
                }}<span class="ui-visually-hidden">, {{ w('people_n', { n: x.n }) }}</span></template
            >
        </li>
    </ul>
</template>

<style>
.l-cloud {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 0.15rem 1rem;
    padding-block: var(--kds-space-8);
}

.l-cloud > li {
    max-inline-size: 100%;
    line-height: 1.35;
    overflow-wrap: anywhere;
    transition: font-size var(--kds-motion-spatial-slow) var(--kds-ease-standard);
}

.l-cloud-top {
    color: var(--kds-color-primary);
    font-weight: var(--kds-weight-strong);
}

.l-cloud-mid {
    font-weight: var(--kds-weight-strong);
}

.l-cloud-low {
    color: var(--kds-color-on-surface-variant);
}

.l-cloud-word {
    display: inline-flex;
    align-items: baseline;
    gap: 0.35em;
    min-block-size: var(--ui-control);
    padding-inline: var(--kds-space-8);
    border-radius: var(--kds-radius-s);
}

.l-cloud-n {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
}
</style>
