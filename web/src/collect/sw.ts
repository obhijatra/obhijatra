// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The service worker of the collection app: it keeps every file of the app on the device, so that the
// app opens and forms can be filled in without any connection. It never touches /api or /osp: records
// and answers of the server are only for the encrypted store.
//
// One version is one cache. It is filled while the version before it goes on working, and a new
// version takes over only when a page says so (state/update.ts).

export {};

/** Written in by scripts/vite-service-worker.ts: the version, and the address and mark of every file. */
declare const __SHELL__: { version: string; files: [address: string, mark: string][] };
declare const self: ServiceWorkerGlobalScope;

interface ServiceWorkerGlobalScope extends EventTarget {
    readonly clients: { claim(): Promise<void> };
    readonly location: Location;
    readonly registration: { readonly active: unknown };
    skipWaiting(): Promise<void>;
}
interface Late extends Event {
    waitUntil(work: Promise<unknown>): void;
}
interface Fetching extends Late {
    readonly request: Request;
    respondWith(answer: Promise<Response>): void;
}

const PREFIX = 'obhijatra-app-';
const { version, files } = __SHELL__;
const NAME = PREFIX + version;
const PAGE = '/collect/index.html';
/** Files whose name changes with their content; the others are asked for by their mark. */
const isNamedByContent = (address: string) => address.startsWith('/assets/');
/** How a file was packed for the way does not matter here. */
const anyway = { ignoreVary: true };
const known = new Set(files.map(([address]) => address));

/**
 * Fetches what is missing, a few files at a time. What an attempt has stored stays when it is cut
 * short, so on a poor line every start brings the rest nearer.
 */
async function fill(): Promise<void> {
    const cache = await caches.open(NAME);
    const missing: [string, string][] = [];
    for (const file of files) if (!(await cache.match(file[0], anyway))) missing.push(file);
    const next = async (): Promise<void> => {
        for (let file = missing.shift(); file; file = missing.shift()) await take(cache, ...file);
    };
    await Promise.all([next(), next(), next(), next()]);
}

async function take(cache: Cache, address: string, mark: string): Promise<void> {
    const old = isNamedByContent(address) ? await caches.match(address, anyway) : undefined;
    const got = old ?? (await fetch(isNamedByContent(address) ? address : `${address}?${mark}`));
    // A page of a Wi-Fi network that wants a password would otherwise become part of the app.
    if (!got.ok || got.redirected || got.type !== 'basic') throw new Error(`${address}: ${got.status}`);
    await cache.put(address, got);
}

self.addEventListener('install', (e) => {
    (e as Late).waitUntil(fill());
});

self.addEventListener('activate', (e) => {
    (e as Late).waitUntil(
        (async () => {
            const names = (await caches.keys()).filter((n) => n.startsWith(PREFIX) && n !== NAME);
            await Promise.all(names.map((n) => caches.delete(n)));
            // From the first visit on, so that the parts that open later are there without a connection.
            await self.clients.claim();
        })(),
    );
});

self.addEventListener('message', (e) => {
    const { data, ports } = e as MessageEvent<string>;
    if (data === 'take over') void self.skipWaiting();
    if (data === 'which version') ports[0]?.postMessage(version);
});

self.addEventListener('fetch', (e) => {
    const { request } = e as Fetching;
    const url = new URL(request.url);
    if (request.method !== 'GET' || url.origin !== self.location.origin) return;
    const isPage = request.mode === 'navigate' && url.pathname.startsWith('/collect/');
    const address = isPage ? PAGE : url.pathname;
    // Everything the app does not consist of goes its own way: /api, /osp, other parts of the website.
    if (!known.has(address)) return;
    (e as Fetching).respondWith(
        (async () => (await (await caches.open(NAME)).match(address, anyway)) ?? fetch(request))(),
    );
});
