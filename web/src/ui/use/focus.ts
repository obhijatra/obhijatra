// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { nextTick } from 'vue';

const CAN_FOCUS =
    'a[href], button:not(:disabled), input:not(:disabled):not([type="hidden"]), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])';

/** The controls inside an element that Tab reaches, in page order. */
export function focusable(root: ParentNode): HTMLElement[] {
    return [...root.querySelectorAll<HTMLElement>(CAN_FOCUS)].filter((el) => el.getClientRects().length > 0);
}

/**
 * Moves focus to a heading or panel that is not a control, so that screen readers read on from
 * there. Use after a page change or when a step replaces another.
 */
export async function moveFocusTo(
    find: () => HTMLElement | null | undefined,
    options?: FocusOptions,
): Promise<void> {
    await nextTick();
    const el = find();
    if (!el) return;
    if (el.tabIndex < 0 && !el.hasAttribute('tabindex')) el.tabIndex = -1;
    el.focus(options);
}

let locks = 0;

/** Stops the page behind a dialog from scrolling. Returns the function that undoes it. */
export function lockScroll(): () => void {
    const root = document.documentElement;
    if (locks++ === 0) {
        const bar = window.innerWidth - root.clientWidth;
        root.style.overflow = 'hidden';
        // The page must not jump sideways when its scroll bar goes.
        if (bar > 0) root.style.paddingInlineEnd = `${bar}px`;
    }
    let done = false;
    return () => {
        if (done) return;
        done = true;
        if (--locks === 0) {
            root.style.overflow = '';
            root.style.paddingInlineEnd = '';
        }
    };
}
