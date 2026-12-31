// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { JPEG_QUALITY, preparePicture, type PictureWish, UnknownPicture } from './prepare';

export type Request = { readonly id: number; readonly file: Blob; readonly wish: PictureWish };
export type Reply =
    | { readonly id: number; readonly blob: Blob }
    | { readonly id: number; readonly failed: 'unknown' | 'other' };

addEventListener('message', async ({ data: { id, file, wish } }: MessageEvent<Request>) => {
    const answer = (reply: Reply) => (self as unknown as Worker).postMessage(reply);
    try {
        const blob = await preparePicture(file, wish, (width, height) => {
            const canvas = new OffscreenCanvas(width, height);
            return { canvas, toBlob: (type) => canvas.convertToBlob({ type, quality: JPEG_QUALITY }) };
        });
        answer({ id, blob });
    } catch (e) {
        answer({ id, failed: e instanceof UnknownPicture ? 'unknown' : 'other' });
    }
});
