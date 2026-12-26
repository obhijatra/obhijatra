// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, onBeforeUnmount, ref, watch, type ComputedRef, type Ref } from 'vue';
import '../styles/edges.css';
import { onResize } from './resize';

/** How far an end fades, in px. */
export const FADE = 40;

/**
 * For a row to swipe through whose scroll bar is hidden: the end that hides something fades out, so that
 * people see that there is more. Bind the result to the row as its classes.
 */
export function useEdges(row: Readonly<Ref<HTMLElement | null>>): ComputedRef<string[]> {
    const before = ref(false);
    const after = ref(false);

    function measure() {
        const el = row.value;
        if (!el) return;
        // From right to left the browser counts below nought.
        const at = Math.abs(el.scrollLeft);
        before.value = at > 1;
        after.value = at < el.scrollWidth - el.clientWidth - 1;
    }

    let stop = () => {};
    watch(
        row,
        (el) => {
            stop();
            if (!el) return;
            const unsized = onResize([el, ...el.children], measure);
            el.addEventListener('scroll', measure, { passive: true });
            stop = () => {
                unsized();
                el.removeEventListener('scroll', measure);
            };
        },
        { flush: 'post' },
    );
    onBeforeUnmount(() => stop());

    return computed(() => [
        'ui-edges',
        ...(before.value ? ['ui-edges-before'] : []),
        ...(after.value ? ['ui-edges-after'] : []),
    ]);
}
