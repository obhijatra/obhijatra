// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { JPEG_QUALITY, preparePicture, type PictureWish, UnknownPicture } from './prepare';
import type { Reply, Request } from './worker';

export { UnknownPicture, type PictureWish } from './prepare';

let worker: Worker | null | undefined;
let count = 0;

/** A 12-megapixel photo takes a cheap phone a second or more; meanwhile the page must go on answering. */
function start(): Worker | null {
    try {
        const made = new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' });
        made.addEventListener('error', () => (worker = null));
        return made;
    } catch {
        return null;
    }
}

function inWorker(on: Worker, file: Blob, wish: PictureWish): Promise<Reply> {
    const id = ++count;
    return new Promise((resolve, reject) => {
        const heard = ({ data }: MessageEvent<Reply>) => {
            if (data.id !== id) return;
            on.removeEventListener('message', heard);
            resolve(data);
        };
        on.addEventListener('message', heard);
        on.addEventListener('error', reject, { once: true });
        on.postMessage({ id, file, wish } satisfies Request);
    });
}

function onPage(file: Blob, wish: PictureWish): Promise<Blob> {
    return preparePicture(file, wish, (width, height) => {
        const canvas = Object.assign(document.createElement('canvas'), { width, height });
        return { canvas, toBlob: (type) => blobOf(canvas, type) };
    });
}

export function blobOf(canvas: HTMLCanvasElement, type: string): Promise<Blob> {
    return new Promise((resolve, reject) =>
        canvas.toBlob(
            (blob) => (blob ? resolve(blob) : reject(new Error('nothing was drawn'))),
            type,
            JPEG_QUALITY,
        ),
    );
}

/** The photo as the record should hold it. Throws UnknownPicture when it cannot be read. */
export async function picture(file: Blob, wish: PictureWish): Promise<Blob> {
    if (worker === undefined) worker = typeof OffscreenCanvas === 'undefined' ? null : start();
    if (worker) {
        const reply = await inWorker(worker, file, wish).catch(() => null);
        if (reply && 'blob' in reply) return reply.blob;
        if (reply?.failed === 'unknown') throw new UnknownPicture();
    }
    // Older browsers have no drawing in workers.
    return onPage(file, wish);
}
