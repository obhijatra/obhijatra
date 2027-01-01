// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { sha256 } from '@/device/crypto/hash';

// Keeps the page of a link on the device, so that it opens without a connection: exactly the files that it has
// fetched, not the whole website. Whoever answers one form on a phone pays for no more than that form needs. The
// answers are not here; they are in store.ts.

const PREFIX = 'obhijatra-form-';
const PAGE = '/f/index.html';

let asked = false;

/** Call when the form is on the screen. What comes later is added by sw.ts. */
export async function keepPage(): Promise<void> {
    if (asked || import.meta.env.DEV || !('caches' in globalThis) || !navigator.serviceWorker) return;
    asked = true;
    let name = '';
    try {
        await navigator.serviceWorker.register('/f/sw.js', { scope: '/f/', updateViaCache: 'none' });
        const page = await fetch(PAGE, { cache: 'no-cache', credentials: 'omit' });
        const html = await page.clone().text();
        const mine = [...document.querySelectorAll<HTMLScriptElement>('script[type=module][src]')];
        // The server has been updated since this page was opened: the next visit keeps the new one.
        if (!page.ok || page.redirected || !mine.every((s) => html.includes(s.getAttribute('src')!))) return;
        name = PREFIX + (await sha256(html)).slice(0, 12);
        const cache = await caches.open(name);
        const files = new Set(
            performance
                .getEntriesByType('resource')
                .map((e) => new URL(e.name))
                .filter((u) => u.origin === location.origin && u.pathname.startsWith('/assets/'))
                .map((u) => u.pathname),
        );
        // They have just been fetched and never change, so the browser takes them from its own store.
        for (const file of files) if (!(await cache.match(file))) await cache.add(file);
        // Last: a page without its files would be worse than none.
        await cache.put(PAGE, page);
        for (const old of await caches.keys())
            if (old.startsWith(PREFIX) && old !== name) await caches.delete(old);
    } catch {
        // It then opens only with a connection. What half a page would take up is of no use to anybody.
        asked = false;
        if (name && !(await caches.match(PAGE, { cacheName: name }).catch(() => true)))
            await caches.delete(name).catch(() => false);
    }
}
