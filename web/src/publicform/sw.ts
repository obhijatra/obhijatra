// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The service worker of forms by link. It opens the page without a connection, from what offline.ts has kept, and
// adds the parts that the page fetches later. It never touches /public: forms and answers are in store.ts.

export {};

declare const self: ServiceWorkerGlobalScope;
interface ServiceWorkerGlobalScope extends EventTarget {
    readonly clients: { claim(): Promise<void> };
    readonly location: Location;
    skipWaiting(): Promise<void>;
}
interface Late extends Event {
    waitUntil(work: Promise<unknown>): void;
}
interface Fetching extends Late {
    readonly request: Request;
    respondWith(answer: Promise<Response>): void;
}

// As in offline.ts. Each service worker is one file, so it imports nothing.
const PREFIX = 'obhijatra-form-';
const PAGE = '/f/index.html';
const PATIENCE = 5_000;
const anyway = { ignoreVary: true };

self.addEventListener('install', () => void self.skipWaiting());
self.addEventListener('activate', (e) => (e as Late).waitUntil(self.clients.claim()));

const ours = async (): Promise<string[]> => (await caches.keys()).filter((n) => n.startsWith(PREFIX));

async function kept(address: string): Promise<Response | undefined> {
    for (const name of await ours()) {
        const found = await (await caches.open(name)).match(address, anyway);
        if (found) return found;
    }
    return undefined;
}

/** The newest page, unless the server does not answer in time. */
async function page(request: Request): Promise<Response> {
    const copy = await kept(PAGE).catch(() => undefined);
    if (!copy) return fetch(request);
    const late = new Promise<Response>((done) => setTimeout(() => done(copy), PATIENCE));
    const now = fetch(request).then(
        // Not the page that a broken server or the Wi-Fi of a hotel has instead.
        (got) => (got.ok ? got : copy),
        () => copy,
    );
    return Promise.race([now, late]);
}

/** Their names change with their content, so a copy is as good as the file. */
async function asset(request: Request, address: string): Promise<Response> {
    const copy = await kept(address).catch(() => undefined);
    if (copy) return copy;
    const got = await fetch(request);
    // A browser without room keeps no more of it, and shows it all the same.
    if (got.ok && got.type === 'basic') await keep(address, got.clone()).catch(() => {});
    return got;
}

async function keep(address: string, file: Response): Promise<void> {
    const [name] = await ours();
    if (name) await (await caches.open(name)).put(address, file);
}

self.addEventListener('fetch', (e) => {
    const { request, respondWith } = e as Fetching;
    const { origin, pathname } = new URL(request.url);
    if (request.method !== 'GET' || origin !== self.location.origin) return;
    const answer = (r: Promise<Response>) => respondWith.call(e, r);
    if (request.mode === 'navigate' && pathname.startsWith('/f/')) answer(page(request));
    else if (pathname.startsWith('/assets/')) answer(asset(request, pathname));
});
