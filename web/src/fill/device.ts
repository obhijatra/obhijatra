// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, onMounted, ref } from 'vue';

/**
 * Saves a moment after the last change, one save at a time, and at once when the page goes out of sight: phones
 * end pages in the background without a word. `write` does the saving; what it throws is kept in `failed`.
 */
export function useAutosave(write: () => unknown) {
    /** When the last save was finished, not when it was asked for. */
    const savedAt = ref<number | null>(null);
    const failed = ref<unknown>(null);
    let timer: ReturnType<typeof setTimeout> | undefined;
    let waiting = false;
    let line: Promise<boolean> = Promise.resolve(true);

    async function run(): Promise<boolean> {
        try {
            await write();
            savedAt.value = Date.now();
            failed.value = null;
            return true;
        } catch (e) {
            failed.value = e;
            return false;
        }
    }

    /** True once everything is saved. */
    function now(): Promise<boolean> {
        clearTimeout(timer);
        waiting = false;
        line = line.then(run);
        return line;
    }

    function soon(): void {
        waiting = true;
        clearTimeout(timer);
        // Writing down a long form takes a cheap phone a moment, so it waits until nobody is pressing anything.
        timer = setTimeout(() => {
            if ('requestIdleCallback' in globalThis)
                requestIdleCallback(() => waiting && void now(), { timeout: 500 });
            else void now();
        }, 300);
    }

    onBeforeUnmount(() => clearTimeout(timer));
    return { savedAt, failed, now, soon };
}

/**
 * Makes the browser's Back do what `back` says instead of leaving the page. One entry is put into the history for
 * it, and taken out again by `release` before the app goes elsewhere.
 */
export function useBackButton(enabled: boolean, back: () => void) {
    let holding = false;
    let released: (() => void) | null = null;

    const hold = () => {
        holding = true;
        // The router of the app around it keeps its own marks in the state, and must find them again.
        history.pushState({ ...(history.state as object | null), fill: true }, '');
    };

    const popped = () => {
        if (released) {
            released();
            released = null;
        } else if (holding) {
            hold();
            back();
        }
    };

    async function release(): Promise<void> {
        if (!holding) return;
        holding = false;
        await new Promise<void>((resolve) => {
            released = resolve;
            // Should the browser not answer, the way out must still be open.
            setTimeout(resolve, 500);
            history.back();
        });
    }

    if (enabled) {
        onMounted(() => {
            hold();
            addEventListener('popstate', popped);
        });
        onBeforeUnmount(() => removeEventListener('popstate', popped));
    }
    return { release };
}

/** Swiping from question to question, for those who have turned it on. */
export function useSwipe(enabled: () => boolean, swiped: (to: 'next' | 'previous') => void) {
    let from: Touch | null = null;
    /** Things that are themselves moved with a finger. */
    const OWN = 'input, textarea, select, canvas, table, audio, video, .fill-map, .fill-rank-grip';

    return {
        onTouchstart(e: TouchEvent) {
            const isOwn = (e.target as Element).closest(OWN) !== null;
            from = enabled() && e.touches.length === 1 && !isOwn ? (e.touches[0] ?? null) : null;
        },
        onTouchend(e: TouchEvent) {
            const to = e.changedTouches[0];
            if (!from || !to) return;
            const across = to.clientX - from.clientX;
            const down = to.clientY - from.clientY;
            from = null;
            if (Math.abs(across) < 72 || Math.abs(across) < 2 * Math.abs(down)) return;
            const rtl = getComputedStyle(e.currentTarget as Element).direction === 'rtl';
            swiped(across < 0 !== rtl ? 'next' : 'previous');
        },
    };
}
