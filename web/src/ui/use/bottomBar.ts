// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, onMounted, type TemplateRef } from 'vue';

/** Tells the page how high the bar at its foot is, so that short messages appear above it. */
export function useBottomBar(bar: TemplateRef<HTMLElement>): void {
    const root = document.documentElement;
    let observer: ResizeObserver | undefined;
    onMounted(() => {
        if (!bar.value) return;
        const el = bar.value;
        observer = new ResizeObserver(() =>
            root.style.setProperty('--ui-bottom-bar', `${el.offsetHeight}px`),
        );
        observer.observe(el);
    });
    onBeforeUnmount(() => {
        observer?.disconnect();
        root.style.removeProperty('--ui-bottom-bar');
    });
}
