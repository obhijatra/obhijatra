// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref } from 'vue';

// People keep the console open for days. When the server gets a new version, its old scripts are gone,
// and pages that have not been opened yet could not be loaded any more.

/** True when the server has another version of the website than the one that is running. */
export const outdated = ref(false);

const EVERY = 10 * 60_000;
let lookedAt = Date.now();

/** The scripts a page starts with. Their names change with their content. */
function scripts(root: ParentNode): string {
    return [...root.querySelectorAll('script[src]')].map((s) => s.getAttribute('src')).join(' ');
}

async function look(): Promise<void> {
    if (outdated.value || document.hidden || Date.now() - lookedAt < EVERY) return;
    lookedAt = Date.now();
    try {
        const res = await fetch('/', { cache: 'no-cache' });
        if (!res.ok) return;
        const there = scripts(new DOMParser().parseFromString(await res.text(), 'text/html'));
        // A page without scripts is not ours, but something on the way to the server.
        if (there && there !== scripts(document)) outdated.value = true;
    } catch {
        // No connection; there will be another time.
    }
}

export function watchVersion(): void {
    if (import.meta.env.DEV) return;
    document.addEventListener('visibilitychange', () => void look());
    setInterval(() => void look(), EVERY);
}

/** Scripts and styles that a page asked for in advance and that did not arrive. */
const missed = new Set<string>();
window.addEventListener(
    'error',
    ({ target }) => {
        if (target instanceof HTMLLinkElement) missed.add(target.href);
    },
    true,
);

/**
 * Safari remembers that they did not arrive and never asks for them again, not even when the page is
 * loaded afresh. Once they have been fetched in another way, it does.
 */
export async function fetchMissed(): Promise<void> {
    await Promise.allSettled([...missed].map((address) => fetch(address, { cache: 'reload' })));
    missed.clear();
}

/** Longer than another website takes to answer on a slow line. */
const LEAVING = 30_000;
let left = -LEAVING;
window.addEventListener('beforeunload', () => (left = Date.now()));

/** Somebody goes on inside the console: they did not leave after all, or thought better of it. */
export const stays = () => void (left = -LEAVING);

/**
 * Firefox stops fetching scripts as soon as somebody goes to another website or loads a page afresh,
 * long before this page is gone. Whoever is leaving must not be called back, so what went wrong now
 * counts only when the page is still here afterwards, such as after a download.
 */
export const staying = () =>
    new Promise<void>((done) => setTimeout(done, Math.max(0, left + LEAVING - Date.now())));

const TRIED = 'obhijatra.loaded-again';

/**
 * A page's script could not be fetched. Most likely it belongs to a version that is gone, so the page
 * is loaded afresh from the server; once, or a broken page would load for ever.
 */
export function loadAgain(address: string): boolean {
    try {
        const last = Number(sessionStorage.getItem(TRIED) ?? 0);
        if (Date.now() - last < 60_000) return false;
        sessionStorage.setItem(TRIED, String(Date.now()));
    } catch {
        return false;
    }
    location.assign(address);
    return true;
}
