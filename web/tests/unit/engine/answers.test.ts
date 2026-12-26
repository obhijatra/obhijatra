// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { decode, encode, Refused, type WrittenType } from '@/engine/answers';
import { FileStore } from '@/engine/files';
import type { Choice, RangeSettings } from '@/engine/types';

const none = { image: null, bigImage: null, audio: null, video: null };
const choices: Choice[] = ['a', 'b', 'c'].map((value) => ({
    value,
    label: { plain: value, nodes: [] },
    gone: false,
    media: none,
    properties: {},
}));
const scale: RangeSettings = {
    start: 0,
    end: 1,
    step: 0.1,
    tickInterval: null,
    placeholder: null,
    ticks: [],
};
const write = (type: WrittenType, value: unknown) => encode(type, value as never, { choices, scale });

describe('answers', () => {
    it.each<[WrittenType, unknown, string]>([
        ['text', 'ক\u09C7\u09BE\u0000', 'ক\u09CB'],
        ['text', 'half \uD83D pair', 'half  pair'],
        ['integer', -7, '-7'],
        ['decimal', 0.1, '0.1'],
        ['decimal', 0.0000001, '0.0000001'],
        ['decimal', -2.5e-9, '-0.0000000025'],
        ['decimal', 1e21, '1000000000000000000000'],
        ['range', 0.1 + 0.2, '0.3'],
        ['date', '2024-02-29', '2024-02-29'],
        ['date', '0099-01-01', '0099-01-01'],
        ['time', '09:05', '09:05:00'],
        ['datetime', '2026-12-26T14:05:00Z', '2026-12-26T14:05:00.000Z'],
        ['datetime', '2026-12-26T14:05:00.5+05:45', '2026-12-26T14:05:00.500+05:45'],
        ['select_multiple', ['c', 'a', 'c'], 'a c'],
        ['rank', ['c', 'a', 'b'], 'c a b'],
        ['geopoint', { lat: 23.7, lon: 90, alt: null, acc: 4 }, '23.7 90.0 0.0 4.0'],
        ['geopoint', { lat: 0.0000004, lon: 90, alt: null, acc: 4 }, '0.0000004 90.0 0.0 4.0'],
        ['acknowledge', true, 'OK'],
        ['acknowledge', false, ''],
        ['text', null, ''],
    ])('%s %j is written %s', (type, value, expected) => expect(write(type, value)).toBe(expected));

    it.each<[WrittenType, unknown]>([
        ['integer', 1.5],
        ['integer', 2 ** 31],
        ['integer', Number.NaN],
        ['decimal', Number.POSITIVE_INFINITY],
        ['decimal', '5'],
        ['range', 1.1],
        ['range', 0.15],
        ['date', '2026-02-29'],
        ['date', '26/12/2026'],
        ['time', '24:00'],
        ['datetime', '2026-12-26'],
        ['datetime', '2026-13-01T10:00'],
        ['select_one', 'd'],
        ['select_multiple', ['a', 'd']],
        ['rank', ['a', 'b']],
        ['rank', ['a', 'b', 'b']],
        ['geopoint', { lat: 91, lon: 0, alt: null, acc: null }],
        ['geopoint', { lat: 0, lon: 0, alt: null, acc: -1 }],
        ['geotrace', [{ lat: 1, lon: 1, alt: null, acc: null }]],
    ])('%s does not take %j', (type, value) => expect(() => write(type, value)).toThrow(Refused));

    it('closes a shape', () => {
        const at = (lat: number, lon: number) => ({ lat, lon, alt: null, acc: null });
        const written = write('geoshape', [at(0, 0), at(0, 1), at(1, 1)]);
        expect(written.split(';')).toHaveLength(4);
        expect(() => write('geoshape', [at(0, 0), at(0, 1), at(0, 0)])).toThrow(Refused);
        expect(decode('geoshape', written)).toHaveLength(4);
    });

    it('come back from what is written', () => {
        expect(decode('geopoint', '23.7 90')).toEqual({ lat: 23.7, lon: 90, alt: null, acc: null });
        expect(decode('select_multiple', '')).toEqual([]);
        expect(decode('integer', '')).toBeNull();
        expect(decode('integer', 'x')).toBeNull();
    });
});

describe('files of a record', () => {
    it('get a name with a time and a known extension', () => {
        const store = new FileStore([], () => 1000);
        const name = (blob: Blob) => store.add(blob).name;
        expect(name(new Blob(['x'], { type: 'audio/webm;codecs=opus' }))).toMatch(/^1000-[a-z0-9]+\.weba$/);
        expect(name(new File(['x'], 'report.DOCX'))).toMatch(/\.docx$/);
        expect(name(new File(['x'], 'evil.a/b'))).toMatch(/\.bin$/);
        expect(name(new Blob(['x']))).toMatch(/\.bin$/);
    });

    it('do not differ by capitals alone', () => {
        const store = new FileStore([], () => 1);
        store.add(new Blob(['x']), 'Audit.csv');
        expect(store.get('audit.CSV')?.name).toBe('Audit.csv');
    });

    it.each(['../x', 'a/b', 'a\\b', '.x', '', 'x\u0007', 'x'.repeat(201)])('cannot be called %j', (name) => {
        expect(() => new FileStore([], () => 1).add(new Blob(['x']), name)).toThrow('not safe');
    });
});
