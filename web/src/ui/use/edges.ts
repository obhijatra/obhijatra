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

    /** Only the room at the end of a row may be out of sight without anything being hidden. */
    function measure() {
        const el = row.value;
        if (!el) return;
        const all = el.getBoundingClientRect();
        const boxes = [...el.children].map((c) => c.getBoundingClientRect()).filter((b) => b.width > 0);
        const left = boxes.some((b) => b.left < all.left - 1);
        const right = boxes.some((b) => b.right > all.right + 1);
        const rtl = getComputedStyle(el).direction === 'rtl';
        [before.value, after.value] = rtl ? [right, left] : [left, right];
    }

    /** Brings what the keyboard has come to out from under the fade. Under a mouse nothing may move. */
    function clear({ target }: FocusEvent) {
        const el = row.value;
        const at = target as Element;
        if (!el || !at.matches(':focus-visible')) return;
        const [all, one] = [el.getBoundingClientRect(), at.getBoundingClientRect()];
        const [left, right] = [one.left - all.left - FADE, one.right - all.right + FADE];
        // The browser stops at the ends of the row, which do not fade. WebKit drops parts of a pixel.
        if (left < 0) el.scrollLeft += Math.floor(left);
        else if (right > 0) el.scrollLeft += Math.ceil(right);
    }

    let stop = () => {};
    watch(
        row,
        (el) => {
            stop();
            if (!el) return;
            const unsized = onResize([el, ...el.children], measure);
            el.addEventListener('scroll', measure, { passive: true });
            el.addEventListener('focusin', clear);
            stop = () => {
                unsized();
                el.removeEventListener('scroll', measure);
                el.removeEventListener('focusin', clear);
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
