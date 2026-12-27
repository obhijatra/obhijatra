// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, reactive, ref, shallowRef, watch, type Ref } from 'vue';

export type Placement = 'below-start' | 'below-end' | 'above';

interface Options {
    placement?: Placement;
    /** Makes the panel at least as wide as what it hangs from. */
    matchWidth?: boolean;
    gap?: number;
    /** The most px the panel may be high; without it, all the room there is. */
    maxHeight?: number;
    /** What scrolls inside the panel, when that is not the panel itself. */
    scroller?: () => HTMLElement | null;
}

const EDGE = 8;

/**
 * Hangs a panel (menu, list, tooltip) from an element: below it, or above when there is more room
 * there, and never outside the window. The panel is drawn at the end of the open dialog, or else of
 * the main part of the page, so that no scrolling box cuts it off; bind `style` to it and Teleport it
 * to `target`.
 */
export function useAnchored(open: Ref<boolean>, options: Options = {}) {
    const anchor = shallowRef<HTMLElement | null>(null);
    const panel = shallowRef<HTMLElement | null>(null);
    const target = shallowRef<HTMLElement>(document.body);
    const style = reactive<Record<string, string>>({ position: 'fixed', insetBlockStart: '0', left: '0' });
    const above = ref(false);

    function place(): void {
        const a = anchor.value?.getBoundingClientRect();
        const el = panel.value;
        if (!a || !el) return;
        const gap = options.gap ?? 4;
        // On phones the keyboard covers part of the window; only the visual viewport knows.
        const view = window.visualViewport;
        const top = view?.offsetTop ?? 0;
        const bottom = top + (view?.height ?? window.innerHeight);
        const width = document.documentElement.clientWidth;

        if (options.matchWidth) style.minInlineSize = `${a.width}px`;
        style.maxInlineSize = `${width - 2 * EDGE}px`;
        const inner = options.scroller?.() ?? el;
        const size = {
            width: el.offsetWidth,
            height: Math.min(
                el.offsetHeight - inner.clientHeight + inner.scrollHeight,
                options.maxHeight ?? Infinity,
            ),
        };

        const roomBelow = bottom - a.bottom - gap - EDGE;
        const roomAbove = a.top - top - gap - EDGE;
        const fits = options.placement === 'above' ? size.height > roomAbove : size.height <= roomBelow;
        above.value = !fits && roomAbove > roomBelow;
        if (options.placement === 'above') above.value = size.height <= roomAbove || roomAbove > roomBelow;
        const height = Math.min(size.height, Math.max(above.value ? roomAbove : roomBelow, 96));

        const rtl = getComputedStyle(anchor.value!).direction === 'rtl';
        const alignRight = (options.placement === 'below-end') !== rtl;
        let left = alignRight ? a.right - size.width : a.left;
        if (options.placement === 'above') left = a.left + (a.width - size.width) / 2;
        left = Math.max(EDGE, Math.min(left, width - size.width - EDGE));

        style.maxBlockSize = `${height}px`;
        style.left = `${Math.round(left)}px`;
        style.insetBlockStart = `${Math.round(above.value ? a.top - gap - height : a.bottom + gap)}px`;
    }

    const watchWindow = (on: boolean) => {
        const change = on ? 'addEventListener' : 'removeEventListener';
        window[change]('scroll', place, { capture: true, passive: true } as AddEventListenerOptions);
        window[change]('resize', place);
        window.visualViewport?.[change]('resize', place);
    };

    watch(
        [open, panel],
        ([isOpen, el]) => {
            if (isOpen && el) {
                place();
                watchWindow(true);
            } else {
                watchWindow(false);
            }
        },
        { flush: 'post' },
    );
    onBeforeUnmount(() => watchWindow(false));

    /** Call before opening. */
    function hangFrom(element: HTMLElement): void {
        anchor.value = element;
        target.value = element.closest<HTMLElement>('dialog, main') ?? document.body;
    }

    return { anchor, panel, target, style, above, place, hangFrom };
}

/** Runs `close` when a press lands outside all of the given elements while `open` is true. */
export function useOutsidePress(
    open: Ref<boolean>,
    inside: () => (HTMLElement | null | undefined)[],
    close: () => void,
): void {
    const press = (e: Event) => {
        const path = e.composedPath();
        if (!inside().some((el) => el && path.includes(el))) close();
    };
    watch(
        open,
        (on) => {
            if (on) document.addEventListener('pointerdown', press, true);
            else document.removeEventListener('pointerdown', press, true);
        },
        { immediate: true },
    );
    onBeforeUnmount(() => document.removeEventListener('pointerdown', press, true));
}
