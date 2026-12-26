// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Ref, onBeforeUnmount, ref, watch } from 'vue';
import { onResize } from './resize';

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
    let stop = () => {};
    watch(body, (el) => {
        stop();
        if (!el) return;
        stop = onResize([el, ...el.children], () => {
            sized?.(el);
            scrolls.value = el.scrollHeight > el.clientHeight + 1;
        });
    });
    onBeforeUnmount(() => stop());
    return scrolls;
}
