// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { GeoPoint } from '@/engine/types';
import { formatNumber } from '@/lib/i18n/format';
import { plainDigits, type Reading } from './typed';

// Places, lines and shapes: measuring them and reading and writing coordinates.

const EARTH = 6_371_008.8;
const rad = (degrees: number) => (degrees * Math.PI) / 180;

/** Metres between two places. */
export function distance(a: GeoPoint, b: GeoPoint): number {
    const dLat = rad(b.lat - a.lat);
    const dLon = rad(b.lon - a.lon);
    const s = Math.sin(dLat / 2) ** 2 + Math.cos(rad(a.lat)) * Math.cos(rad(b.lat)) * Math.sin(dLon / 2) ** 2;
    return 2 * EARTH * Math.asin(Math.min(1, Math.sqrt(s)));
}

export function lengthOf(points: readonly GeoPoint[]): number {
    return points.slice(1).reduce((sum, p, i) => sum + distance(points[i]!, p), 0);
}

/** Square metres inside a shape, on the sphere. */
export function areaOf(points: readonly GeoPoint[]): number {
    let sum = 0;
    points.forEach((p, i) => {
        const q = points[(i + 1) % points.length]!;
        sum += rad(q.lon - p.lon) * (2 + Math.sin(rad(p.lat)) + Math.sin(rad(q.lat)));
    });
    return Math.abs((sum * EARTH * EARTH) / 2);
}

export const samePlace = (a: GeoPoint | undefined, b: GeoPoint | undefined) =>
    a?.lat === b?.lat && a?.lon === b?.lon;

/** A shape ends where it began; for drawing and changing it, that last point is left out. */
export function open(points: readonly GeoPoint[]): readonly GeoPoint[] {
    return points.length > 1 && samePlace(points[0], points.at(-1)) ? points.slice(0, -1) : points;
}

export type Quality = 'good' | 'fair' | 'poor';

/** Good to 10 m, fair to 30 m. */
export function qualityOf(metres: number): Quality {
    if (metres <= 10) return 'good';
    return metres <= 30 ? 'fair' : 'poor';
}

/** 23.81033° · about one metre fine */
export function formatDegrees(degrees: number): string {
    return `${formatNumber(degrees, { minimumFractionDigits: 5, maximumFractionDigits: 5 })}°`;
}

const metric = (value: number, unit: string, decimals = 0) =>
    formatNumber(value, { style: 'unit', unit, unitDisplay: 'short', maximumFractionDigits: decimals });

export function formatLength(metres: number): string {
    return metres < 1000
        ? metric(metres, 'meter', metres < 10 ? 1 : 0)
        : metric(metres / 1000, 'kilometer', 2);
}

/** One coordinate as it was typed, in any digits, or with a letter: `23.81`, `২৩.৮১`, `90.41 W`. */
export function readDegrees(text: string, axis: 'lat' | 'lon'): Reading<number> {
    const s = plainDigits(text)
        .trim()
        .toUpperCase()
        .replace(/[°,\s]+$/, '')
        .replace(/\u2212/g, '-')
        .replace(',', '.');
    if (s === '') return { value: null };
    const [, sign = '', digits = '', letter = ''] =
        /^([+-]?)(\d{1,3}(?:\.\d+)?)\s*°?\s*([NSEW]?)$/.exec(s) ?? [];
    const limit = axis === 'lat' ? 90 : 180;
    const letters = axis === 'lat' ? 'NS' : 'EW';
    const size = Number(digits);
    if (digits === '' || size > limit || (letter !== '' && !letters.includes(letter))) {
        return { wrong: axis === 'lat' ? 'latitude_wrong' : 'longitude_wrong' };
    }
    return { value: sign === '-' || letter === 'S' || letter === 'W' ? -size : size };
}

/** "23.8103, 90.4125" in one go, as maps and messages give it. */
export function readPair(text: string): { lat: number; lon: number } | null {
    const parts = plainDigits(text)
        .trim()
        .split(/\s*[,;]\s*|\s+/);
    if (parts.length !== 2) return null;
    const lat = readDegrees(parts[0]!, 'lat');
    const lon = readDegrees(parts[1]!, 'lon');
    if (!('value' in lat) || !('value' in lon) || lat.value === null || lon.value === null) return null;
    return { lat: lat.value, lon: lon.value };
}

/** The `geometry` of a choice: `23.81 90.41 0 0; 23.82 90.42 0 0`. */
export function readGeometry(text: string): GeoPoint[] {
    return text.split(';').flatMap((part) => {
        const [lat, lon, alt = null, acc = null] = part.trim().split(/\s+/).map(Number);
        if (lat === undefined || lon === undefined || !(Math.abs(lat) <= 90) || !(Math.abs(lon) <= 180)) {
            return [];
        }
        return [{ lat, lon, alt, acc }];
    });
}
