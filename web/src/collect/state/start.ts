// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What this browser can do. The app needs more of a browser than a page to read: without a secure
// connection, storage and locks it could lose answers, so it says so before anybody types one.

export type Obstacle = 'not_secure' | 'old_browser' | 'storage_blocked';

/** Why the app cannot run here at all, or null. */
export async function obstacle(): Promise<Obstacle | null> {
    if (!globalThis.isSecureContext) return 'not_secure';
    const needed =
        'indexedDB' in globalThis &&
        'BroadcastChannel' in globalThis &&
        'WebAssembly' in globalThis &&
        crypto.subtle !== undefined &&
        navigator.locks !== undefined &&
        'findLast' in Array.prototype &&
        looksBehind();
    if (!needed) return 'old_browser';
    try {
        await tryToStore();
        return null;
    } catch {
        return 'storage_blocked';
    }
}

/** The form engine is full of such expressions. Safari before 16.4 does not even load it, so no form would open. */
function looksBehind(): boolean {
    try {
        return new RegExp('(?<=a)b').test('ab');
    } catch {
        return false;
    }
}

/** Stores a key the way the app does, reads it again and cleans up. */
async function tryToStore(): Promise<void> {
    const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt']);
    // A name of its own: two tabs that start at once must not wait for each other.
    const name = `obhijatra-try-${crypto.randomUUID()}`;
    const db = await new Promise<IDBDatabase>((done, fail) => {
        const open = indexedDB.open(name);
        open.onupgradeneeded = () => open.result.createObjectStore('try');
        open.onsuccess = () => done(open.result);
        open.onerror = () => fail(open.error);
        open.onblocked = () => fail(new Error('blocked'));
    });
    try {
        await new Promise<void>((done, fail) => {
            const tx = db.transaction('try', 'readwrite');
            tx.objectStore('try').put(key, 1);
            tx.oncomplete = () => done();
            tx.onerror = tx.onabort = () => fail(tx.error);
        });
    } finally {
        db.close();
        indexedDB.deleteDatabase(name);
    }
}

/**
 * True in a private window, as far as browsers let one know: everything stored there is gone when the
 * window is closed. Safari refuses its file storage in private windows and Firefox its service
 * workers. Chrome does not tell.
 */
export async function isPrivate(): Promise<boolean> {
    const { serviceWorker, storage } = navigator as {
        serviceWorker?: ServiceWorkerContainer;
        storage?: Partial<StorageManager>;
    };
    if (!serviceWorker) return true;
    try {
        await storage?.getDirectory?.();
        return false;
    } catch (e) {
        // Other faults, such as a full disk, have other names.
        return (
            e instanceof DOMException && ['UnknownError', 'SecurityError', 'NotAllowedError'].includes(e.name)
        );
    }
}
