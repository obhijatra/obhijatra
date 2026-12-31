// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Bytes } from './encoding';
import type { Read, Sealed, Write } from './sealing';
import type { StretchCost } from './stretching';

export type { Sealed, StretchCost };

/** The parts of the app that a worker can need, one for each kind of work. */
export type Part = 'stretching' | 'sealing' | 'opening';

export type ToWorker =
    | { type: 'get'; part: Part }
    | { type: 'stretch'; pin: string; salt: Bytes; cost: StretchCost }
    | { type: 'seal'; recipients: string[] }
    | { type: 'open'; secret: string; sealed: Bytes }
    | { type: 'piece'; piece: Bytes | null }
    | { type: 'written' };

export type FromWorker =
    | { type: 'ready' }
    | { type: 'read' }
    | { type: 'write'; piece: Bytes }
    | { type: 'done'; result: unknown }
    | { type: 'failed'; message: string };

/** Turns a PIN into key material without freezing the screen. */
export async function stretchPin(pin: string, salt: Bytes, cost: StretchCost): Promise<Bytes> {
    const worker = await startWorker('stretching');
    if (worker) {
        try {
            return (await converse(worker, { type: 'stretch', pin, salt, cost })) as Bytes;
        } catch {
            // Whatever has stopped the worker: nobody is to be locked out for that, so this thread does it.
        } finally {
            // Ending the worker also frees the memory in which the PIN was.
            worker.terminate();
        }
    }
    return (await import('./stretching')).stretch(pin, salt, cost);
}

export interface Sealer {
    /** Seals one file. Only one at a time. */
    seal(read: Read, write: Write): Promise<Sealed>;
    close(): void;
}

/** Gets ready to seal files to exactly these recipients. */
export async function openSealer(recipients: string[]): Promise<Sealer> {
    const worker = await startWorker('sealing');
    if (!worker) {
        const { seal } = await import('./sealing');
        return { seal: (read, write) => seal(recipients, read, write), close: () => {} };
    }
    return {
        seal: (read, write) => converse(worker, { type: 'seal', recipients }, read, write) as Promise<Sealed>,
        close: () => worker.terminate(),
    };
}

export interface Opener {
    /** Opens one sealed file. As many at a time as there are workers; the others wait their turn. */
    open(sealed: Bytes): Promise<Bytes>;
    /** Ends the workers, and with them every copy of the secret key that they had. */
    close(): void;
}

/** Gets ready to open files with a secret key. The key never leaves this browser. */
export async function openOpener(secret: string, most = 3): Promise<Opener> {
    // One processor is left to the screen.
    const number = Math.max(1, Math.min(most, (navigator.hardwareConcurrency || 2) - 1));
    const started = await Promise.all(Array.from({ length: number }, () => startWorker('opening')));
    const workers = started.filter((w) => w !== null);
    if (!workers.length) {
        const { open } = await import('./opening');
        return { open: (sealed) => open(secret, sealed), close: () => {} };
    }
    const free = [...workers];
    const queue: ((worker: Worker) => void)[] = [];
    return {
        async open(sealed) {
            const worker = free.pop() ?? (await new Promise<Worker>((resolve) => queue.push(resolve)));
            try {
                return (await converse(worker, { type: 'open', secret, sealed })) as Bytes;
            } finally {
                const next = queue.shift();
                if (next) next(worker);
                else free.push(worker);
            }
        },
        close: () => workers.forEach((w) => w.terminate()),
    };
}

/**
 * Null when there are no workers, or none that can load modules (Firefox before 114), or when the worker does not get
 * its part of the app: without a connection, Firefox can ask for it past the service worker, which has it. The work then
 * runs on this thread.
 */
async function startWorker(part: Part): Promise<Worker | null> {
    if (typeof Worker === 'undefined') return null;
    const worker = await new Promise<Worker | null>((resolve) => {
        let worker: Worker;
        try {
            worker = new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' });
        } catch {
            return resolve(null);
        }
        worker.addEventListener('message', () => resolve(worker), { once: true });
        worker.addEventListener('error', (e) => {
            e.preventDefault();
            worker.terminate();
            resolve(null);
        });
    });
    if (!worker) return null;
    try {
        await converse(worker, { type: 'get', part });
        return worker;
    } catch {
        worker.terminate();
        return null;
    }
}

/** Gives the worker one job and serves its reads and writes until it is done. */
function converse(worker: Worker, job: ToWorker, read?: Read, write?: Write): Promise<unknown> {
    return new Promise((resolve, reject) => {
        const finish = (end: () => void) => {
            worker.removeEventListener('message', listen);
            worker.removeEventListener('error', crash);
            end();
        };
        const crash = () => finish(() => reject(new Error('the worker stopped')));
        const send = (m: ToWorker, transfer: Transferable[] = []) => worker.postMessage(m, transfer);
        const listen = async (e: MessageEvent<FromWorker>) => {
            const m = e.data;
            try {
                if (m.type === 'read') {
                    const piece = (await read?.()) ?? null;
                    send({ type: 'piece', piece }, piece ? [piece.buffer] : []);
                } else if (m.type === 'write') {
                    await write?.(m.piece);
                    send({ type: 'written' });
                } else if (m.type === 'done') finish(() => resolve(m.result));
                else if (m.type === 'failed') finish(() => reject(new Error(m.message)));
            } catch (error) {
                finish(() => reject(error as Error));
            }
        };
        worker.addEventListener('message', listen);
        worker.addEventListener('error', crash);
        send(job);
    });
}
