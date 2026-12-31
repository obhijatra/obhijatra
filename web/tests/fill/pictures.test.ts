// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { exifOf, kindOf, sizeOf, strip, withExif } from '@/fill/pictures/strip';

const text = (s: string) => [...s].map((c) => c.charCodeAt(0));
const bytes = (...parts: (number | string | number[] | Uint8Array)[]) =>
    new Uint8Array(
        parts.flatMap((p) => (typeof p === 'string' ? text(p) : typeof p === 'number' ? [p] : [...p])),
    );
const holds = (b: Uint8Array, words: string) => Buffer.from(b).includes(words);

const PLACE = 'place=23.8103,90.4125';
const segment = (marker: number, ...inside: (string | number[])[]) => {
    const body = bytes(...inside);
    return bytes(0xff, marker, (body.length + 2) >> 8, (body.length + 2) & 255, body);
};
/** An Exif block as a phone writes it: which way up, then more, here the place. */
const exif = (turned: number, little = false) => {
    const short = (n: number) => (little ? [n, 0] : [0, n]);
    const long = (n: number) => (little ? [n, 0, 0, 0] : [0, 0, 0, n]);
    const tag = little ? [0x12, 0x01] : [0x01, 0x12];
    return segment(
        0xe1,
        'Exif',
        [0, 0],
        little ? 'II' : 'MM',
        short(42),
        long(8),
        short(1),
        tag,
        [...short(3), ...long(1), ...short(turned), 0, 0, ...long(0)],
        PLACE,
    );
};
const FRAME = segment(0xc0, [8, 0, 30, 0, 40, 1, 1, 0x11, 0]);
const SCAN = bytes(segment(0xda, [1, 1, 0, 0, 63, 0]), [0x12, 0xff, 0x00, 0x34, 0xff, 0xd0, 0x56]);
const END = [0xff, 0xd9];
const jpeg = (...segments: Uint8Array[]) => bytes(0xff, 0xd8, ...segments, FRAME, SCAN, END);

describe('a JPEG photo', () => {
    it('loses the place, notes and whatever is behind it, and keeps picture and colours', () => {
        const photo = bytes(
            jpeg(
                segment(0xe0, 'JFIF', [0]),
                exif(1),
                segment(0xe1, 'http://ns.adobe.com/xap/1.0/', [0], PLACE),
                segment(0xe2, 'ICC_PROFILE', [0], 'colours'),
                segment(0xe2, 'MPF', [0], PLACE),
                segment(0xed, 'Photoshop', PLACE),
                segment(0xfe, PLACE),
            ),
            'a film of the same moment ',
            PLACE,
        );
        const plain = strip(photo)!;
        expect(holds(plain, '23.8103')).toBe(false);
        expect(holds(plain, 'film')).toBe(false);
        expect(holds(plain, 'colours')).toBe(true);
        expect(Buffer.from(plain).includes(Buffer.from(bytes(FRAME, SCAN, END)))).toBe(true);
        expect(sizeOf(plain)).toEqual({ width: 40, height: 30 });
    });

    it.each([false, true])('stays the right way up (little end first: %s)', (little) => {
        const plain = strip(jpeg(exif(6, little)))!;
        expect(holds(plain, '23.8103')).toBe(false);
        // Read again with the other function, which turns the number to "upright".
        const block = exifOf(plain)!;
        expect(block).toHaveLength(36);
        const was = plain.subarray(2, 38);
        expect(was[29]).toBe(6);
    });

    it('can keep its place when it is made smaller', () => {
        const block = exifOf(jpeg(exif(6)))!;
        expect(holds(block, '23.8103')).toBe(true);
        const again = withExif(jpeg(), block);
        expect(holds(again, '23.8103')).toBe(true);
        expect(kindOf(again)).toBe('jpeg');
        // The picture has been turned already, so its block must not turn it a second time.
        expect(block[29]).toBe(1);
    });

    it('is refused when it breaks off or is damaged', () => {
        expect(strip(jpeg(exif(1)).subarray(0, 20))).toBeNull();
        expect(strip(bytes(0xff, 0xd8, 0, 0, 0, 0))).toBeNull();
        expect(strip(new Uint8Array())).toBeNull();
        // An Exif block that points outside of itself.
        const wild = exif(6);
        wild.set([0xff, 0xff, 0xff, 0x00], 14);
        expect(holds(strip(jpeg(wild))!, '23.8103')).toBe(false);
    });
});

describe('PNG and WebP pictures', () => {
    const chunk = (name: string, inside: string | number[]) => {
        const body = bytes(inside);
        return bytes([0, 0, 0, body.length], name, body, [0, 0, 0, 0]);
    };
    const png = bytes(
        [0x89],
        'PNG\r\n\x1a\n',
        chunk('IHDR', [0, 0, 0, 40, 0, 0, 0, 30, 8, 2, 0, 0, 0]),
        chunk('tEXt', PLACE),
        chunk('eXIf', PLACE),
        chunk('IDAT', 'picture'),
        chunk('IEND', []),
        PLACE,
    );
    it('lose it as well', () => {
        const plain = strip(png)!;
        expect(sizeOf(plain)).toEqual({ width: 40, height: 30 });
        expect(holds(plain, '23.8103')).toBe(false);
        expect(holds(plain, 'picture')).toBe(true);
        expect(strip(png.subarray(0, 60))).toBeNull();
    });
    it('say no longer that something follows which is gone', () => {
        const part = (name: string, inside: string | number[]) => {
            const body = bytes(inside);
            return bytes(name, [body.length, 0, 0, 0], body, body.length % 2 ? [0] : []);
        };
        const inside = bytes(
            'WEBP',
            part('VP8X', [0b1100, 0, 0, 0, 39, 0, 0, 29, 0, 0]),
            part('VP8 ', 'picture'),
            part('EXIF', PLACE),
            part('XMP ', PLACE),
        );
        const plain = strip(bytes('RIFF', [inside.length, 0, 0, 0], inside))!;
        expect(kindOf(plain)).toBe('webp');
        expect(holds(plain, '23.8103')).toBe(false);
        expect(holds(plain, 'picture')).toBe(true);
        expect(plain[20]).toBe(0);
        expect(plain[4]).toBe(plain.length - 8);
    });
});
