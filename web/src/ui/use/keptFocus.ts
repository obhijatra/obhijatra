// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, onMounted } from 'vue';
import { moveFocusTo } from './focus';

/** What lies over a page and goes away as a whole. */
const OVER = 'dialog, .ui-snack-host';
const HEADING = 'h1, h2, h3, h4, h5, h6, [role="heading"]';
const ROW = 'tr:not([aria-hidden]), li, article';
/** What can hold the focus for the things in it: a row, a named group, or what a page has made ready for that. */
const AROUND = `${ROW}, [role="group"], [tabindex]`;

/** A control and where it stands. Browsers keep a range at its place when what stood there goes away. */
interface Place {
    at: HTMLElement;
    where: Range;
}

function placeOf(at: HTMLElement): Place {
    const where = document.createRange();
    where.setStartBefore(at);
    return { at, where };
}

/** What is nearest to a place whose control has gone, when `fresh` has come at the same moment. */
function nearest(where: Range, fresh: readonly Element[]): HTMLElement | undefined {
    const box = where.startContainer as Element;
    const before = (el: Element) => where.comparePoint(el, 0) <= 0;
    // "Show more" goes away with the last page: on with the first row of that.
    const added = fresh.find((el) => {
        const last = el.previousElementSibling;
        return el.matches(ROW) && before(el) && last?.matches(ROW) && !fresh.includes(last);
    });
    // The next row, or else the one before. A table of which only a part is drawn loses rows by scrolling.
    const rows = [...box.children].filter((el) => el.matches(ROW) && !el.matches('[aria-rowindex]'));
    const next = [...box.children].find((el) => !before(el));
    const instead = next && fresh.includes(next) ? next.querySelector(HEADING) : undefined;
    const above = [...(box.closest(OVER) ?? document).querySelectorAll(`${HEADING}, ${AROUND}`)]
        .filter((el) => before(el) && (el.matches(HEADING) || el.contains(box)))
        .findLast((el) => el.getClientRects().length > 0);
    const found = added ?? rows.find((el) => !before(el)) ?? rows.at(-1) ?? instead ?? above;
    return found as HTMLElement | undefined;
}

const nowhere = () => !document.activeElement || document.activeElement === document.body;

/** Only as far as is needed. Where somebody is already is in view when a part of it is. */
function bringIntoView(el: Element, { at, where }: Place): void {
    const { top, bottom } = el.getBoundingClientRect();
    const here = el === at || el.contains(where.startContainer);
    if (!here || bottom < 0 || top > innerHeight) el.scrollIntoView({ block: 'nearest' });
}

/**
 * Keeps the place of whoever uses the keyboard or a screen reader. A button often disappears when it has
 * done its work, and the row of a deleted thing takes its buttons along. Browsers then drop the focus, and
 * a screen reader starts at the top of the page. Here what stands nearest takes it: the next row, the one
 * before, what has come instead, or the row, group or heading that the button belonged to. Wherever a page
 * itself moves the focus, that counts. Used once per page, by <PageOverlays>.
 */
export function useKeptFocus(): void {
    let last: { at: Element; keyboard: boolean } | undefined;
    /** Where on the page the focus is or, while something lies over the page, was before that. */
    let page: Place | undefined;
    let over: (Place & { lying: Element }) | undefined;

    function came({ target }: FocusEvent) {
        const at = target as HTMLElement;
        last = { at, keyboard: at.matches(':focus-visible') };
        const lying = at.closest(OVER);
        over = lying ? { ...placeOf(at), lying } : undefined;
        if (!lying) page = placeOf(at);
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

    const gone = new MutationObserver((changes) => {
        if (!last || last.at.isConnected) return;
        const { keyboard } = last;
        last = undefined;
        const added = changes.flatMap((c) => [...c.addedNodes]).filter((n) => n instanceof Element);
        // The page may know a better place, and says so right after the change.
        requestAnimationFrame(() => {
            if (!nowhere()) return;
            // A list that changes all the time may have lost some again by now.
            const fresh = added.filter((el) => el.isConnected);
            for (const place of [over?.lying.isConnected ? over : undefined, page]) {
                if (!place) continue;
                const stays = place.at.isConnected && !place.at.matches(':disabled');
                const sign = stays ? place.at : nearest(place.where, fresh);
                if (!sign) continue;
                // Under a finger or a mouse the page must stay where it is.
                if (keyboard) bringIntoView(sign, place);
                return void moveFocusTo(() => sign, { preventScroll: true });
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
