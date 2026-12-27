// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The other end of background.ts: slow work away from the screen's thread.
import type { FromWorker, Part, ToWorker } from './background';
import type { Bytes } from './encoding';

const scope = self as unknown as {
    postMessage(message: FromWorker, transfer?: Transferable[]): void;
    addEventListener(type: 'message', fn: (e: MessageEvent<ToWorker>) => void): void;
};

/** What read() and write() are waiting for. The page answers in the order it was asked. */
const waiting: { read: ((piece: Bytes | null) => void)[]; write: (() => void)[] } = { read: [], write: [] };

scope.addEventListener('message', (e) => {
    const m = e.data;
    if (m.type === 'piece') waiting.read.shift()?.(m.piece);
    else if (m.type === 'written') waiting.write.shift()?.();
    else void work(m);
});

const get: Record<Part, () => Promise<unknown>> = {
    stretching: () => import('./stretching'),
    sealing: () => import('./sealing'),
    opening: () => import('./opening'),
};

async function work(m: Extract<ToWorker, { type: 'get' | 'stretch' | 'seal' | 'open' }>) {
    try {
        if (m.type === 'get') {
            await get[m.part]();
            scope.postMessage({ type: 'done', result: null });
            return;
        }
        if (m.type === 'stretch') {
            const { stretch } = await import('./stretching');
            scope.postMessage({ type: 'done', result: await stretch(m.pin, m.salt, m.cost) });
            return;
        }
        if (m.type === 'open') {
            const { open } = await import('./opening');
            const result = await open(m.secret, m.sealed);
            scope.postMessage({ type: 'done', result }, [result.buffer]);
            return;
        }
        const { seal } = await import('./sealing');
        const read = () =>
            new Promise<Bytes | null>((resolve) => {
                waiting.read.push(resolve);
                scope.postMessage({ type: 'read' });
            });
        const write = (piece: Bytes) =>
            new Promise<void>((resolve) => {
                waiting.write.push(resolve);
                scope.postMessage({ type: 'write', piece }, [piece.buffer]);
            });
        scope.postMessage({ type: 'done', result: await seal(m.recipients, read, write) });
    } catch (e) {
        scope.postMessage({ type: 'failed', message: e instanceof Error ? e.message : String(e) });
    }
}

scope.postMessage({ type: 'ready' });
