// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, shallowRef, type ShallowRef } from 'vue';
import { type Landing, landing, type Line } from './model/moving';
import type { Outline } from './model/outline';
import { isWithin, type Position } from './model/tree';

// Moving lines of the outline with the mouse or a finger. The keys and the menu of a line do the same (keys.ts).

export interface Drag {
    ids: ReadonlySet<number>;
    /** Where the pointer is in the window. */
    x: number;
    y: number;
    /** Where it would land now: a line at this height of the list and this deep, or into a folded group. */
    lands: (Landing & { top: number; into?: number }) | null;
}

interface Options {
    list: () => HTMLElement | null;
    outline: () => Outline;
    lines: () => readonly Line[];
    /** Everything that moves when this line is taken: the chosen ones, or it alone. */
    taken: (id: number) => ReadonlySet<number>;
    allowed: (ids: ReadonlySet<number>, to: Position) => boolean;
    unfold: (id: number) => void;
    drop: (ids: ReadonlySet<number>, to: Position) => void;
}

/** How far a group is indented, in px; --outline-indent in OutlineTree says the same. */
export const INDENT = 16;
/** A press that moves less, in px, is a click. */
const SLACK = 5;
/** So near to the edge, in px, the list begins to scroll, and by so much in each frame at most. */
const EDGE = 48;
const PACE = 16;
/** So long, in ms, a folded group is pointed at until it opens. */
const WAIT = 700;

export function useDragging(options: Options): {
    drag: Readonly<ShallowRef<Drag | null>>;
    /** For the pointer that goes down on a line. */
    press: (e: PointerEvent, id: number) => void;
} {
    const drag = shallowRef<Drag | null>(null);
    let stop = () => {};

    function press(e: PointerEvent, id: number) {
        if (e.button !== 0 || !e.isPrimary || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
        stop();
        const { clientX, clientY, pointerId } = e;
        let at = { x: clientX, y: clientY };
        let frame = 0;
        let waiting: { id: number; since: number } | null = null;
        const listening = new AbortController();
        const on = { signal: listening.signal };

        const begin = () => {
            const list = options.list();
            if (!list) return stop();
            // The pointer may leave the window without letting go.
            list.setPointerCapture(pointerId);
            drag.value = { ids: options.taken(id), ...at, lands: null };
            frame = requestAnimationFrame(tick);
        };
        /** Where the pointer is now, also when the list has moved below it. */
        const look = () => {
            const now = drag.value;
            const list = options.list();
            if (!now || !list) return;
            const own = options.outline().byId.get(id);
            const depth = (own?.depth ?? 0) + Math.round((at.x - clientX) / INDENT);
            const lands = under(list, now.ids, at.y, depth);
            drag.value = { ids: now.ids, ...at, lands };
            if (lands?.into === undefined) waiting = null;
            else if (waiting?.id !== lands.into) waiting = { id: lands.into, since: performance.now() };
            else if (performance.now() - waiting.since > WAIT) options.unfold(lands.into);
        };
        const tick = () => {
            frame = requestAnimationFrame(tick);
            const list = options.list();
            if (list && (scrollBy(list, at.y) || waiting)) look();
        };
        const end = (e: PointerEvent) => {
            if (e.pointerId !== pointerId) return;
            const done = drag.value;
            if (done && e.type === 'pointerup') {
                swallowClick();
                if (done.lands) options.drop(done.ids, done.lands.to);
            }
            stop();
        };

        stop = () => {
            listening.abort();
            cancelAnimationFrame(frame);
            drag.value = null;
            stop = () => {};
        };
        window.addEventListener(
            'pointermove',
            (e) => {
                if (e.pointerId !== pointerId) return;
                at = { x: e.clientX, y: e.clientY };
                if (!drag.value && Math.hypot(at.x - clientX, at.y - clientY) > SLACK) begin();
                look();
            },
            on,
        );
        window.addEventListener('pointerup', end, on);
        window.addEventListener('pointercancel', end, on);
        window.addEventListener('blur', () => stop(), on);
        window.addEventListener(
            'keydown',
            (e) => {
                if (!drag.value || e.key !== 'Escape') return;
                e.preventDefault();
                e.stopPropagation();
                stop();
            },
            { ...on, capture: true },
        );
    }

    function under(list: HTMLElement, ids: ReadonlySet<number>, y: number, depth: number): Drag['lands'] {
        const outline = options.outline();
        const lines = options.lines().filter((line) => !isWithin(line.item, ids));
        const boxOf = (i: number) =>
            list.querySelector(`[data-item="${lines[i]!.item.id}"]`)?.getBoundingClientRect() ??
            new DOMRect();
        // The first line whose middle is below the pointer.
        let [low, high] = [0, lines.length];
        while (low < high) {
            const middle = (low + high) >> 1;
            const { top, height } = boxOf(middle);
            if (top + height / 2 < y) low = middle + 1;
            else high = middle;
        }
        const start = list.getBoundingClientRect().top;
        for (const i of [low - 1, low]) {
            const line = lines[i];
            if (!line || line.open !== false) continue;
            const { top, height } = boxOf(i);
            const to = { parent: line.item.id, before: null };
            if (y > top + height / 4 && y < top + (height * 3) / 4 && options.allowed(ids, to))
                return { to, depth: line.item.depth, top: top - start, into: line.item.id };
        }
        const there = landing(outline, lines, ids, low, depth);
        const top = low > 0 ? boxOf(low - 1).bottom : lines.length ? boxOf(0).top : start;
        return options.allowed(ids, there.to) ? { ...there, top: top - start } : null;
    }

    onScopeDispose(() => stop());
    return { drag, press };
}

/** Letting go of what was dragged is no click on the line below it. */
function swallowClick() {
    const swallow = (e: Event) => {
        e.preventDefault();
        e.stopPropagation();
    };
    window.addEventListener('click', swallow, { capture: true, once: true });
    setTimeout(() => window.removeEventListener('click', swallow, true));
}

/** Scrolls what the list is in when the pointer is at its edge. True when it has moved. */
function scrollBy(list: HTMLElement, y: number): boolean {
    let box: Element = list;
    while (box.parentElement && !(scrolls(box) && box.scrollHeight > box.clientHeight + 1))
        box = box.parentElement;
    const whole = box === document.documentElement;
    const { top, bottom } = whole ? { top: 0, bottom: innerHeight } : box.getBoundingClientRect();
    const [above, below] = [y - Math.max(top, 0), Math.min(bottom, innerHeight) - y];
    const near = above < EDGE ? above - EDGE : below < EDGE ? EDGE - below : 0;
    if (!near) return false;
    const before = box.scrollTop;
    box.scrollTop += Math.round(Math.max(-1, Math.min(1, near / EDGE)) * PACE);
    return box.scrollTop !== before;
}
const scrolls = (box: Element): boolean => /auto|scroll/.test(getComputedStyle(box).overflowY);
