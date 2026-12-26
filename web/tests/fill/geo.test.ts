// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { GeoPoint } from '@/engine/types';
import { areaOf, distance, lengthOf, open, readDegrees, readGeometry, readPair } from '@/fill/geo';
import { metresPerPixel, project, roundBelow, unproject, viewOf } from '@/fill/map/project';

const at = (lat: number, lon: number): GeoPoint => ({ lat, lon, alt: null, acc: null });

describe('measuring', () => {
    it('knows how long a degree is', () => {
        expect(distance(at(0, 0), at(1, 0))).toBeCloseTo(111_195, 0);
        expect(distance(at(60, 0), at(60, 1))).toBeCloseTo(55_597, -1);
        expect(lengthOf([at(0, 0), at(1, 0), at(0, 0)])).toBeCloseTo(222_390, 0);
        expect(lengthOf([at(0, 0)])).toBe(0);
    });
    it('knows how large a field is, whichever way round it was walked', () => {
        const side = 100 / 111_195.08;
        const field = [at(0, 0), at(0, side), at(side, side), at(side, 0)];
        expect(areaOf(field)).toBeCloseTo(10_000, 0);
        expect(areaOf(field.toReversed())).toBeCloseTo(10_000, 0);
        expect(areaOf([...field, field[0]!])).toBeCloseTo(10_000, 0);
        expect(open([...field, field[0]!])).toEqual(field);
    });
});

describe('coordinates by hand', () => {
    it.each([
        ['23.8103', 'lat', 23.8103],
        ['২৩.৮১০৩', 'lat', 23.8103],
        ['23,8103', 'lat', 23.8103],
        ['23.8103° N', 'lat', 23.8103],
        ['33.9 s', 'lat', -33.9],
        ['-90.4125', 'lon', -90.4125],
        ['70.5W', 'lon', -70.5],
        ['180', 'lon', 180],
    ] as const)('reads %s', (text, axis, value) => expect(readDegrees(text, axis)).toEqual({ value }));

    it.each([
        ['91', 'lat', 'latitude_wrong'],
        ['23.8 E', 'lat', 'latitude_wrong'],
        ['181', 'lon', 'longitude_wrong'],
        ['east', 'lon', 'longitude_wrong'],
    ] as const)('refuses %s', (text, axis, wrong) => expect(readDegrees(text, axis)).toEqual({ wrong }));

    it('reads both at once, as a message has them', () => {
        expect(readPair('23.8103, 90.4125')).toEqual({ lat: 23.8103, lon: 90.4125 });
        expect(readPair('২৩.৮১০৩ ৯০.৪১২৫')).toEqual({ lat: 23.8103, lon: 90.4125 });
        expect(readPair('23.8103')).toBeNull();
        expect(readPair('123.8, 90.4')).toBeNull();
    });
    it('reads the places of choices, and leaves out what is none', () => {
        expect(readGeometry('23.81 90.41 0 0; 23.82 90.42 5 3')).toEqual([
            { lat: 23.81, lon: 90.41, alt: 0, acc: 0 },
            { lat: 23.82, lon: 90.42, alt: 5, acc: 3 },
        ]);
        expect(readGeometry('')).toEqual([]);
        expect(readGeometry('here; 95 10; 23.8 90.4')).toEqual([
            { lat: 23.8, lon: 90.4, alt: null, acc: null },
        ]);
    });
});

describe('the map', () => {
    it('puts places where they are', () => {
        expect(project(at(0, 0))).toEqual({ x: 0.5, y: 0.5 });
        const there = unproject(project(at(23.8103, 90.4125)));
        expect(there.lat).toBeCloseTo(23.8103, 9);
        expect(there.lon).toBeCloseTo(90.4125, 9);
        expect(unproject({ x: 1.25, y: 0.5 }).lon).toBeCloseTo(-90, 9);
    });
    it('shows all places at once, and one from close by', () => {
        const all = [at(23.7, 90.3), at(23.9, 90.5)];
        const view = viewOf(all, 360, 280);
        const size = 256 * 2 ** view.zoom;
        for (const place of all.map(project)) {
            expect(Math.abs(place.x - view.x) * size).toBeLessThan(180);
            expect(Math.abs(place.y - view.y) * size).toBeLessThan(140);
        }
        expect(viewOf([at(23.7, 90.3)], 360, 280).zoom).toBe(17);
        expect(viewOf([], 360, 280).zoom).toBe(1);
    });
    it('has a scale in round numbers', () => {
        expect(metresPerPixel({ x: 0.5, y: 0.5, zoom: 0 })).toBeCloseTo(156_543, 0);
        expect([0.7, 1, 4.9, 57, 230, 999].map(roundBelow)).toEqual([0.5, 1, 2, 50, 200, 500]);
    });
});
