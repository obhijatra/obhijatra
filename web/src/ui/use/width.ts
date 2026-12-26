// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, onMounted, readonly, ref, type Ref, type TemplateRef } from 'vue';

/** The width of an element in px, kept up to date. 0 until it is on the page. */
export function useWidth(element: TemplateRef<HTMLElement>): Readonly<Ref<number>> {
    const width = ref(0);
    let observer: ResizeObserver | undefined;
    onMounted(() => {
        if (!element.value) return;
        // Measured once by hand, because the observer reports only after the first paint.
        width.value = element.value.clientWidth;
        observer = new ResizeObserver(([entry]) => {
            if (entry) width.value = Math.round(entry.contentRect.width);
        });
        observer.observe(element.value);
    });
    onBeforeUnmount(() => observer?.disconnect());
    return readonly(width);
}
