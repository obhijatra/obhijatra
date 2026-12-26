// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive } from 'vue';

// The service worker keeps the whole app on the device (../sw.ts). A new version is fetched in the
// background, and pages get it only when no form is open, in any tab: at the next start, or when the
// person says so. Two versions of the app never run side by side.

export const update = reactive({
    /**
     * - no: this browser cannot keep the app; it works only with a connection;
     * - coming: it is being fetched;
     * - kept: the app opens without a connection.
     */
    offline: 'coming' as 'no' | 'coming' | 'kept',
    /** A new version is here in full and waits for its turn. */
    ready: false,
    /** Somebody asked for the new version, but a form is open in another tab. */
    blocked: false,
    /** This start brought a new version. */
    done: false,
});

/** Held, shared, by every tab in which a form is open. */
const FORM_OPEN = 'obhijatra-form-open';
/** Which version ran here last. */
const VERSION = 'obhijatra.version';
const lookEveryMs = 3_600_000;

let registration: ServiceWorkerRegistration | undefined;

/** Keeps every tab on this version until the returned function is called. */
export async function holdVersion(): Promise<() => void> {
    return new Promise((done) => {
        void navigator.locks.request(FORM_OPEN, { mode: 'shared' }, async () => {
            await new Promise<void>((release) => done(release));
        });
    });
}

/**
 * Lets the new version take over and loads the page again. False when a form is open in another tab;
 * then nothing happens.
 */
export async function applyUpdate(): Promise<boolean> {
    const worker = registration?.active;
    if (!worker || !update.ready) return false;
    return navigator.locks.request(FORM_OPEN, { ifAvailable: true }, async (lock) => {
        update.blocked = !lock;
        if (!lock) return false;
        worker.postMessage('take over');
        // The page is loaded again when the worker says that it is done. Until then no form may be opened.
        await new Promise((r) => setTimeout(r, 5_000));
        return true;
    });
}

function watchArrival(worker: ServiceWorker | null): void {
    worker?.addEventListener('statechange', () => {
        if (worker.state !== 'activated') return;
        update.offline = 'kept';
        versionsOf(worker).then(compare, () => {});
    });
}

async function keep(workers: ServiceWorkerContainer): Promise<void> {
    try {
        registration = await workers.register('/collect/sw.js', {
            scope: '/collect/',
            updateViaCache: 'none',
        });
    } catch {
        // Without a connection the one from last time goes on.
        registration = (await workers.getRegistration('/collect/').catch(() => undefined)) ?? registration;
    }
    if (registration?.active) update.offline = 'kept';
    watchArrival(registration?.installing ?? null);
}

interface Versions {
    /** What pages get when they are loaded. */
    inUse: string;
    newest: string;
}

function compare({ inUse, newest }: Versions): void {
    update.ready = inUse !== newest;
}

/** Remembers which version runs here, and says so when it was another one before. */
function remember({ inUse }: Versions): void {
    // Of several tabs that are loaded again together, each says it: what the tab itself had counts first.
    const before = sessionStorage.getItem(VERSION) ?? localStorage.getItem(VERSION);
    update.done = before !== null && before !== inUse;
    sessionStorage.setItem(VERSION, inUse);
    localStorage.setItem(VERSION, inUse);
}

/** Asks a service worker which versions of the app it has. */
function versionsOf(worker: ServiceWorker): Promise<Versions> {
    return new Promise((done, failed) => {
        const { port1, port2 } = new MessageChannel();
        port1.onmessage = (e: MessageEvent<Versions>) => done(e.data);
        setTimeout(() => failed(new Error('the service worker does not answer')), 10_000);
        worker.postMessage('which version', [port2]);
    });
}

/** Call first when the page opens. The page may be loaded again as a new version while this runs. */
export async function startUpdates(): Promise<void> {
    const workers = (navigator as { serviceWorker?: ServiceWorkerContainer }).serviceWorker;
    if (!workers || import.meta.env.DEV) {
        update.offline = 'no';
        return;
    }
    const wasKept = workers.controller !== null;
    workers.addEventListener('message', (e: MessageEvent<string>) => {
        if (e.data === 'new version') location.reload();
    });
    workers.startMessages();
    await keep(workers);
    // Nothing to tell where the browser refuses. The very first version may be a while on its way.
    const asked = workers.ready
        .then(({ active }) => versionsOf(active!))
        .then((versions) => {
            remember(versions);
            compare(versions);
        })
        .catch(() => {});
    if (wasKept) await asked;
    registration?.addEventListener('updatefound', () => watchArrival(registration?.installing ?? null));
    // Nothing is open yet in this tab, so this is the moment.
    if (update.ready) await applyUpdate();
    let lookedAt = Date.now();
    const look = () => {
        if (document.hidden) return;
        // The first copy of the app broke off half-way: go on as soon as there is a chance.
        if (update.offline === 'coming' && !registration?.installing) void keep(workers);
        else if (Date.now() - lookedAt >= lookEveryMs) void lookForUpdate();
        else return;
        lookedAt = Date.now();
    };
    document.addEventListener('visibilitychange', look);
    addEventListener('online', look);
    setInterval(look, 60_000);
}

/** Asks the server for a newer version now. One that is there is fetched in the background. */
export async function lookForUpdate(): Promise<'newest' | 'coming' | 'failed'> {
    try {
        await registration?.update();
    } catch {
        // Without a connection there will be another time.
        return 'failed';
    }
    return registration?.installing || registration?.waiting || update.ready ? 'coming' : 'newest';
}
