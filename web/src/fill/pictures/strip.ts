// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What a photo file says besides the picture: where and when it was taken, on which phone, often a small copy of
// the whole picture. It is cut out of the file itself, so the picture loses nothing.

export type PictureKind = 'jpeg' | 'png' | 'webp';

export function kindOf(b: Uint8Array): PictureKind | null {
    if (b[0] === 0xff && b[1] === 0xd8) return 'jpeg';
    if (b[0] === 0x89 && ascii(b, 1, 3) === 'PNG') return 'png';
    return ascii(b, 0, 4) === 'RIFF' && ascii(b, 8, 4) === 'WEBP' ? 'webp' : null;
}

function ascii(b: Uint8Array, at: number, length: number): string {
    return String.fromCharCode(...b.subarray(at, at + length));
}

const view = (b: Uint8Array) => new DataView(b.buffer, b.byteOffset, b.byteLength);

function join(parts: readonly Uint8Array[]): Uint8Array<ArrayBuffer> {
    const all = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
    let at = 0;
    for (const part of parts) {
        all.set(part, at);
        at += part.length;
    }
    return all;
}

// ---- JPEG ----

interface Segment {
    readonly marker: number;
    /** With its marker and length. */
    readonly bytes: Uint8Array;
}

interface Jpeg {
    readonly segments: readonly Segment[];
    /** From the first scan to the end of the picture. */
    readonly scans: Uint8Array;
}

/** Null for a file that breaks off or makes no sense. */
function readJpeg(b: Uint8Array): Jpeg | null {
    const segments: Segment[] = [];
    const v = view(b);
    let at = 2;
    while (at + 4 <= b.length) {
        if (b[at] !== 0xff) return null;
        const marker = b[at + 1]!;
        if (marker === 0xff) {
            at++;
            continue;
        }
        // Start of scan: the picture itself, up to its end mark. Phones put films and further pictures behind it.
        if (marker === 0xda) return { segments, scans: b.subarray(at, endOfPicture(b, at)) };
        const end = at + 2 + v.getUint16(at + 2);
        if (end > b.length) return null;
        segments.push({ marker, bytes: b.subarray(at, end) });
        at = end;
    }
    return null;
}

function endOfPicture(b: Uint8Array, from: number): number {
    let at = from;
    while (at + 1 < b.length) {
        if (b[at] !== 0xff) at++;
        else if (b[at + 1] === 0xd9) return at + 2;
        else {
            const marker = b[at + 1]!;
            // Inside a scan FF is followed by 00 or a restart mark; other marks bring a block with a length.
            const within = marker === 0 || marker === 0xff || (marker >= 0xd0 && marker <= 0xd7);
            at += within ? (marker === 0xff ? 1 : 2) : 2 + (b[at + 2]! << 8) + b[at + 3]!;
        }
    }
    return b.length;
}

const isExif = ({ marker, bytes }: Segment) => marker === 0xe1 && ascii(bytes, 4, 4) === 'Exif';

/** Colours need the profile (ICC) and Adobe's mark; the first block says that it is a JPEG at all. */
function isNeeded({ marker, bytes }: Segment): boolean {
    if (marker < 0xe0 || marker > 0xef) return marker !== 0xfe;
    if (marker === 0xe0) return ascii(bytes, 4, 4) === 'JFIF';
    if (marker === 0xe2) return ascii(bytes, 4, 11) === 'ICC_PROFILE';
    return marker === 0xee && ascii(bytes, 4, 5) === 'Adobe';
}

/** Where the number that says which way up the photo is stands in its Exif block. */
function orientationAt(exif: Uint8Array): { at: number; little: boolean } | null {
    const start = 10;
    if (exif.length < start + 14) return null;
    const v = view(exif);
    const little = ascii(exif, start, 2) === 'II';
    const first = start + v.getUint32(start + 4, little);
    if (first + 2 > exif.length) return null;
    const count = v.getUint16(first, little);
    for (let i = 0; i < count; i++) {
        const at = first + 2 + 12 * i;
        if (at + 12 > exif.length) return null;
        if (v.getUint16(at, little) === 0x0112) return { at: at + 8, little };
    }
    return null;
}

function orientationOf(exif: Uint8Array | undefined): number {
    const found = exif && orientationAt(exif);
    return found ? view(exif).getUint16(found.at, found.little) : 1;
}

/** An Exif block that says which way up the photo is and nothing else. */
function onlyOrientation(value: number): Uint8Array {
    // prettier-ignore
    return new Uint8Array([
        0xff, 0xe1, 0, 34, 0x45, 0x78, 0x69, 0x66, 0, 0,
        0x4d, 0x4d, 0, 42, 0, 0, 0, 8,
        0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, value, 0, 0,
        0, 0, 0, 0,
    ]);
}

const START = new Uint8Array([0xff, 0xd8]);

function stripJpeg(b: Uint8Array): Uint8Array<ArrayBuffer> | null {
    const jpeg = readJpeg(b);
    if (!jpeg) return null;
    const turned = orientationOf(jpeg.segments.find(isExif)?.bytes);
    const kept = jpeg.segments.filter(isNeeded).map((s) => s.bytes);
    const upright = turned > 1 && turned <= 8 ? [onlyOrientation(turned)] : [];
    return join([START, ...upright, ...kept, jpeg.scans]);
}

/** The Exif block of a photo, turned upright, for one that has been made smaller and must keep its place. */
export function exifOf(b: Uint8Array): Uint8Array | null {
    const found = kindOf(b) === 'jpeg' ? readJpeg(b)?.segments.find(isExif)?.bytes : undefined;
    if (!found) return null;
    const exif = found.slice();
    const turned = orientationAt(exif);
    if (turned) view(exif).setUint16(turned.at, 1, turned.little);
    return exif;
}

export function withExif(jpeg: Uint8Array, exif: Uint8Array): Uint8Array<ArrayBuffer> {
    return join([START, exif, jpeg.subarray(2)]);
}

// ---- PNG and WebP ----

function stripPng(b: Uint8Array): Uint8Array<ArrayBuffer> | null {
    const v = view(b);
    const kept = [b.subarray(0, 8)];
    let at = 8;
    while (at + 12 <= b.length) {
        const end = at + 12 + v.getUint32(at);
        const name = ascii(b, at + 4, 4);
        if (end > b.length) return null;
        if (!['eXIf', 'tEXt', 'zTXt', 'iTXt', 'tIME'].includes(name)) kept.push(b.subarray(at, end));
        if (name === 'IEND') return join(kept);
        at = end;
    }
    return null;
}

function stripWebp(b: Uint8Array): Uint8Array<ArrayBuffer> | null {
    const v = view(b);
    const kept: Uint8Array[] = [];
    let at = 12;
    while (at + 8 <= b.length) {
        const size = v.getUint32(at + 4, true);
        const end = at + 8 + size + (size % 2);
        const name = ascii(b, at, 4);
        if (at + 8 + size > b.length) return null;
        if (name === 'VP8X') {
            const chunk = b.slice(at, end);
            // Its flags say that Exif and XMP follow, which is no longer so.
            chunk[8]! &= ~0b1100;
            kept.push(chunk);
        } else if (name !== 'EXIF' && name !== 'XMP ') kept.push(b.subarray(at, end));
        at = end;
    }
    const all = join([b.slice(0, 12), ...kept]);
    view(all).setUint32(4, all.length - 8, true);
    return all;
}

/** The same picture without what else the file says. Null for files this cannot be done with. */
export function strip(b: Uint8Array): Uint8Array<ArrayBuffer> | null {
    const kind = kindOf(b);
    if (kind === 'jpeg') return stripJpeg(b);
    if (kind === 'png') return stripPng(b);
    return kind === 'webp' ? stripWebp(b) : null;
}

/** Width and height in px without drawing it; null when the file does not say so plainly. */
export function sizeOf(b: Uint8Array): { width: number; height: number } | null {
    const v = view(b);
    if (kindOf(b) === 'png' && b.length > 24) return { width: v.getUint32(16), height: v.getUint32(20) };
    if (kindOf(b) !== 'jpeg') return null;
    const frame = readJpeg(b)?.segments.find(
        ({ marker }) => marker >= 0xc0 && marker <= 0xcf && ![0xc4, 0xc8, 0xcc].includes(marker),
    );
    if (!frame) return null;
    const f = view(frame.bytes);
    return { width: f.getUint16(7), height: f.getUint16(5) };
}
