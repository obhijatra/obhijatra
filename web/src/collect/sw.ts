// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The service worker of the collection app: it keeps every file of the app on the device, so that the
// app opens and forms can be filled in without any connection. It never touches /api or /osp: records
// and answers of the server are only for the encrypted store.
//
// One version is one cache. It is filled while the version before it goes on working, and pages get the
// new one only after a page has said so (state/update.ts). The worker itself is always the newest: one
// that waits for its turn is lost in Firefox when the browser is closed meanwhile, and the app would then
// not open without a connection. So the worker takes over at once and goes on handing out the version in
// use, whose name is kept in a cache of its own.

export {};

/** Written in by scripts/vite-service-worker.ts: the version, and the address and mark of every file. */
declare const __SHELL__: { version: string; files: [address: string, mark: string][] };
declare const self: ServiceWorkerGlobalScope;

interface ServiceWorkerGlobalScope extends EventTarget {
    readonly clients: {
        claim(): Promise<void>;
        matchAll(which: { includeUncontrolled: boolean }): Promise<{ postMessage(said: string): void }[]>;
    };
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
const CHOICE = 'obhijatra-in-use';
const CHOSEN = '/collect/version-in-use';

/** The version that pages get. Until one has been chosen, or when it is lost, it is this one. */
async function choice(): Promise<string> {
    const chosen = await (await (await caches.open(CHOICE)).match(CHOSEN))?.text();
    return chosen && (await caches.has(PREFIX + chosen)) ? chosen : version;
}
let inUse: Promise<string> | undefined;

async function use(chosen: string): Promise<void> {
    await (await caches.open(CHOICE)).put(CHOSEN, new Response(chosen));
    inUse = undefined;
    const names = (await caches.keys()).filter((n) => n.startsWith(PREFIX));
    const old = names.filter((n) => n !== NAME && n !== PREFIX + chosen);
    await Promise.all(old.map((n) => caches.delete(n)));
}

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
    (e as Late).waitUntil(fill().then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
    (e as Late).waitUntil(
        (async () => {
            await use(await choice());
            // From the first visit on, so that the parts that open later are there without a connection.
            await self.clients.claim();
        })(),
    );
});

/** From now on pages get this version. Those that are open hear of it and are loaded again. */
async function takeOver(): Promise<void> {
    await use(version);
    for (const page of await self.clients.matchAll({ includeUncontrolled: true }))
        page.postMessage('new version');
}

self.addEventListener('message', (e) => {
    const { data, ports } = e as MessageEvent<string>;
    if (data === 'take over') (e as Event as Late).waitUntil(takeOver());
    if (data === 'which version')
        (e as Event as Late).waitUntil(
            choice().then((chosen) => ports[0]?.postMessage({ inUse: chosen, newest: version })),
        );
});

async function answer(request: Request, address: string): Promise<Response> {
    const cache = await caches.open(PREFIX + (await (inUse ??= choice())));
    return (await cache.match(address, anyway)) ?? fetch(request);
}

self.addEventListener('fetch', (e) => {
    const { request } = e as Fetching;
    const url = new URL(request.url);
    if (request.method !== 'GET' || url.origin !== self.location.origin) return;
    if (/^\/(api|osp)\//.test(url.pathname)) return;
    // The version in use can have files that this one does not know, so all others are looked for.
    const isPage = request.mode === 'navigate' && url.pathname.startsWith('/collect/');
    (e as Fetching).respondWith(answer(request, isPage ? PAGE : url.pathname));
});
