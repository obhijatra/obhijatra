// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, onScopeDispose, ref, useId, type ComputedRef } from 'vue';
import { appearance, scheme } from '../theme/theme';

/** Data that means good, bad or in between keeps those colours; anything else takes its turn. */
export type MarkTone = 'success' | 'warning' | 'error' | 'neutral';

export interface Series {
    key: string;
    label: string;
    values: readonly number[];
    tone?: MarkTone;
}

/** How many series can be told apart without colour. More are added up as "Other". */
export const MOST_SERIES = 6;

export interface Mark {
    /** Class that colours the mark; see ChartFrame.vue. */
    class: string;
    /** A pattern for the fill, where colour is not enough. */
    fill: string | undefined;
}

export interface Marks {
    id: string;
    patterned: ComputedRef<boolean>;
    mark(at: number, tone?: MarkTone): Mark;
}

/**
 * The look of each series. The first four differ in lightness, so that they stay apart for people
 * who see colours differently and on a grey printer; the fifth and sixth are hatched. In high
 * visibility, where all colours are close to black or white, every series after the first has a
 * pattern.
 */
export function useMarks(): Marks {
    const id = useId();
    const list = matchMedia('(forced-colors: active)');
    const forced = ref(list.matches);
    const look = () => (forced.value = list.matches);
    list.addEventListener('change', look);
    onScopeDispose(() => list.removeEventListener('change', look));

    const patterned = computed(() => forced.value || scheme.value.endsWith('-hc'));
    const mark = (at: number, tone?: MarkTone): Mark => {
        const pattern = patterned.value ? at % MOST_SERIES : at === 4 ? 1 : at === 5 ? 2 : 0;
        if (pattern) return { class: 'ui-mark ui-mark-pattern', fill: `url(#${id}-${pattern})` };
        return { class: `ui-mark ui-mark-${tone ?? (at % 4) + 1}`, fill: undefined };
    };
    return { id, patterned, mark };
}

/** How much larger than usual letters are, by the choice made here or in the browser. */
export const letters = computed(() => {
    void appearance.text;
    return (parseFloat(getComputedStyle(document.documentElement).fontSize) || 16) / 16;
});
