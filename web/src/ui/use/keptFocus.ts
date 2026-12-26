// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, onMounted } from 'vue';
import { moveFocusTo } from './focus';

/** What lies over a page and goes away as a whole. */
const OVER = 'dialog, .ui-snack-host';

/** The elements around one, from the inside out, as far as `end` and without that. */
function around(el: Element, end: Element): Element[] {
    const all: Element[] = [];
    for (let at = el.parentElement; at && at !== end; at = at.parentElement) all.push(at);
    return all;
}

/** What says where one is in this part of a page: a box that scrolls by keyboard, or its heading. */
const signOf = (part: Element) =>
    part.matches('[tabindex="0"]')
        ? (part as HTMLElement)
        : [...part.querySelectorAll<HTMLElement>('h1, h2, h3')].find((h) => h.getClientRects().length > 0);

const nowhere = () => !document.activeElement || document.activeElement === document.body;

/**
 * Keeps the place of whoever uses the keyboard or a screen reader. A button often disappears when it has
 * done its work, and the row of a deleted thing takes its buttons along. Browsers then drop the focus, and
 * a screen reader starts at the top of the page. Here the heading of the same part of the page takes it.
 * Wherever a page itself moves the focus, that counts. Used once per page, by <PageOverlays>.
 */
export function useKeptFocus(): void {
    let last: { at: Element; keyboard: boolean } | undefined;
    /** Where on the page the focus is or, while something lies over the page, was before that. */
    let page: Element[] = [];
    let over: Element[] = [];

    function came({ target }: FocusEvent) {
        const at = target as Element;
        last = { at, keyboard: at.matches(':focus-visible') };
        const lying = at.closest(OVER);
        over = lying ? around(at, lying) : [];
        if (!lying) page = around(at, document.body);
    }

    /** Somebody pressed beside all controls: they left it on purpose. */
    function went({ target, relatedTarget }: FocusEvent) {
        if (relatedTarget) return;
        // Chromium says the same when it takes the element away, so only what is still there counts.
        requestAnimationFrame(() => {
            if (last?.at === target && last.at.isConnected && document.hasFocus() && nowhere())
                last = undefined;
        });
    }

    const gone = new MutationObserver(() => {
        if (!last || last.at.isConnected) return;
        const { keyboard } = last;
        last = undefined;
        // The page may know a better place, and says so right after the change.
        requestAnimationFrame(() => {
            if (!nowhere()) return;
            for (const part of [...over, ...page, document.body]) {
                const sign = part.isConnected && signOf(part);
                // Under a finger or a mouse the page must stay where it is.
                if (sign) return void moveFocusTo(() => sign, { preventScroll: !keyboard });
            }
        });
    });

    onMounted(() => {
        document.addEventListener('focusin', came);
        document.addEventListener('focusout', went);
        gone.observe(document.body, { childList: true, subtree: true });
    });
    onBeforeUnmount(() => {
        document.removeEventListener('focusin', came);
        document.removeEventListener('focusout', went);
        gone.disconnect();
    });
}
