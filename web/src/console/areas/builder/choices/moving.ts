// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, shallowRef, type ShallowRef } from 'vue';

// Moving the rows of a list with the mouse or a finger. The menu of the handle and Alt with an arrow do the same.

export interface Moving {
    id: number;
    /** The row before which it would land; null for the end of the list. */
    before: number | null;
}

/** A press that moves less, in px, is a click. */
const SLACK = 5;
/** So near to the edge of the window, in px, the page begins to scroll. */
const EDGE = 56;
const PACE = 12;

/** `list` has the rows as its children, with their number in data-choice. */
export function useMoving(
    list: () => HTMLElement | null,
    drop: (id: number, before: number | null) => void,
): { moving: Readonly<ShallowRef<Moving | null>>; press: (e: PointerEvent, id: number) => void } {
    const moving = shallowRef<Moving | null>(null);
    let stop = () => {};

    function press(e: PointerEvent, id: number) {
        if (e.button !== 0 || !e.isPrimary) return;
        stop();
        const { clientY: from, pointerId } = e;
        let y = from;
        let frame = 0;
        const listening = new AbortController();
        const on = { signal: listening.signal };
        const look = () => {
            const rows = [...(list()?.children ?? [])].filter(
                (el): el is HTMLElement => el instanceof HTMLElement && !!el.dataset['choice'],
            );
            const next = rows.find((el) => {
                const { top, height } = el.getBoundingClientRect();
                return y < top + height / 2;
            });
            const before = next ? Number(next.dataset['choice']) : null;
            if (moving.value?.before !== before) moving.value = { id, before };
        };
        const tick = () => {
            frame = requestAnimationFrame(tick);
            const push = y < EDGE ? -PACE : y > innerHeight - EDGE ? PACE : 0;
            if (!push) return;
            scroller(list()).scrollBy(0, push);
            look();
        };
        stop = () => {
            listening.abort();
            cancelAnimationFrame(frame);
            moving.value = null;
            stop = () => {};
        };
        window.addEventListener(
            'pointermove',
            (move) => {
                if (move.pointerId !== pointerId) return;
                y = move.clientY;
                if (!moving.value) {
                    if (Math.abs(y - from) < SLACK) return;
                    frame = requestAnimationFrame(tick);
                }
                look();
            },
            on,
        );
        window.addEventListener(
            'pointerup',
            () => {
                const done = moving.value;
                if (done) {
                    // Letting go of the handle would otherwise open its menu.
                    const swallow = (click: Event) => {
                        click.preventDefault();
                        click.stopPropagation();
                    };
                    window.addEventListener('click', swallow, { capture: true, once: true });
                    setTimeout(() => window.removeEventListener('click', swallow, true));
                }
                stop();
                if (done && done.before !== done.id) drop(done.id, done.before);
            },
            on,
        );
        window.addEventListener('pointercancel', () => stop(), on);
        window.addEventListener(
            'keydown',
            (key) => {
                if (key.key !== 'Escape' || !moving.value) return;
                key.preventDefault();
                key.stopPropagation();
                stop();
            },
            { ...on, capture: true },
        );
    }

    onScopeDispose(() => stop());
    return { moving, press };
}

/** What scrolls around an element: a column of the page, or the page itself. */
function scroller(from: HTMLElement | null): Element {
    for (let box = from; box; box = box.parentElement)
        if (/auto|scroll/.test(getComputedStyle(box).overflowY) && box.scrollHeight > box.clientHeight + 1)
            return box;
    return document.documentElement;
}
