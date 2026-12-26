// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { exifOf, kindOf, sizeOf, strip, withExif } from './strip';

export interface PictureWish {
    /** The most px the longer side may have; null leaves the size as it is. */
    readonly maxPixels: number | null;
    /** The form asks for photos with the place they were taken at. */
    readonly keepPlace: boolean;
}

/** A canvas in a worker or on the page. */
export interface Drawing {
    readonly canvas: OffscreenCanvas | HTMLCanvasElement;
    toBlob(type: string): Promise<Blob>;
}

/** No way was found to read the picture, so its hidden data cannot be taken out either. */
export class UnknownPicture extends Error {}

const type = (kind: string) => `image/${kind}`;

/**
 * Takes out what a photo file says about where and when it was taken, and makes it smaller where the form says
 * so. Throws UnknownPicture for a file that is no picture this browser can read.
 */
export async function preparePicture(
    file: Blob,
    { maxPixels, keepPlace }: PictureWish,
    draw: (width: number, height: number) => Drawing,
): Promise<Blob> {
    const bytes = new Uint8Array(await file.arrayBuffer());
    const kind = kindOf(bytes);
    const size = sizeOf(bytes);
    const fits = maxPixels === null || (size !== null && Math.max(size.width, size.height) <= maxPixels);
    if (kind && fits) {
        if (keepPlace) return new Blob([bytes], { type: type(kind) });
        const plain = strip(bytes);
        if (plain) return new Blob([plain], { type: type(kind) });
    }

    // Drawing it anew leaves everything but the picture behind, whatever kind of file it was.
    const picture = await createImageBitmap(file).catch((e: unknown) => {
        throw new UnknownPicture('the browser cannot read this picture', { cause: e });
    });
    const longest = Math.max(picture.width, picture.height);
    const share = maxPixels === null ? 1 : Math.min(1, maxPixels / longest);
    const drawing = draw(Math.round(picture.width * share), Math.round(picture.height * share));
    const { canvas } = drawing;
    const pen = canvas.getContext('2d') as
        CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D | null;
    if (!pen) throw new Error('no canvas');
    pen.imageSmoothingQuality = 'high';
    const isPng = kind === 'png';
    if (!isPng) {
        // JPEG has no "see-through": without a ground it would come out black.
        pen.fillStyle = 'white';
        pen.fillRect(0, 0, canvas.width, canvas.height);
    }
    pen.drawImage(picture, 0, 0, canvas.width, canvas.height);
    picture.close();
    const small = await drawing.toBlob(isPng ? 'image/png' : 'image/jpeg');
    const exif = keepPlace && !isPng ? exifOf(bytes) : null;
    if (!exif) return small;
    return new Blob([withExif(new Uint8Array(await small.arrayBuffer()), exif)], { type: 'image/jpeg' });
}

/** How much detail a photo keeps when it is written anew; more makes files larger, not better to look at. */
export const JPEG_QUALITY = 0.86;
