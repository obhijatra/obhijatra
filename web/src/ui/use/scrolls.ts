// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Ref, onBeforeUnmount, ref, watch } from 'vue';

/**
 * Whether the content of a dialog is longer than the room for it. It then takes the keyboard, to be
 * scrolled with the arrow keys even when there is no control in it. `sized` runs first each time the
 * content or its room gets another size.
 */
export function useScrolls(
    body: Readonly<Ref<HTMLElement | null>>,
    sized?: (el: HTMLElement) => void,
): Ref<boolean> {
    const scrolls = ref(false);
    let observer: ResizeObserver | undefined;
    let frame = 0;
    const stop = () => {
        observer?.disconnect();
        cancelAnimationFrame(frame);
    };
    watch(body, (el) => {
        stop();
        if (!el) return;
        const measure = () => {
            sized?.(el);
            scrolls.value = el.scrollHeight > el.clientHeight + 1;
        };
        // Not right away: what this changes gives the dialog another size, and a browser reports it as
        // an error when that happens while it tells about sizes.
        observer = new ResizeObserver(() => {
            cancelAnimationFrame(frame);
            frame = requestAnimationFrame(measure);
        });
        for (const part of [el, ...el.children]) observer.observe(part);
    });
    onBeforeUnmount(stop);
    return scrolls;
}
