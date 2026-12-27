// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { GeoPoint } from '@/engine/types';

// The flat map of the world that web maps share (Web Mercator): a square from 0 to 1 both ways.

/**
 * Pictures for the ground of a map, 256 px square, numbered as web maps number them. The app that has an offline
 * map file gives one of these; without it the map shows a grid of coordinates.
 */
export interface TileSource {
    readonly minZoom: number;
    readonly maxZoom: number;
    /** Whom the map is from; its makers ask for this to be shown. */
    readonly attribution?: string;
    /** Null where there is no picture. */
    tile(zoom: number, x: number, y: number): Promise<Blob | null>;
}

export const TILE = 256;
/** Where the square ends, 85° north and south. */
const EDGE = 85.05;

export interface Spot {
    readonly x: number;
    readonly y: number;
}

export interface View extends Spot {
    readonly zoom: number;
}

export type LatLon = Pick<GeoPoint, 'lat' | 'lon'>;

export function project({ lat, lon }: LatLon): Spot {
    const s = Math.sin((Math.min(Math.max(lat, -EDGE), EDGE) * Math.PI) / 180);
    return { x: lon / 360 + 0.5, y: 0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI) };
}

export function unproject({ x, y }: Spot): LatLon {
    const lon = (((x % 1) + 1) % 1) * 360 - 180;
    const lat = (Math.atan(Math.sinh(Math.PI * (1 - 2 * y))) * 180) / Math.PI;
    return { lat: Math.min(Math.max(lat, -EDGE), EDGE), lon };
}

export const MIN_ZOOM = 1;
export const MAX_ZOOM = 21;
/** How close to come when there is only one place to show: a few houses. */
const ONE_PLACE = 17;
/** For looking around: a village. */
export const NEARBY = 16;

export function worldSize(zoom: number): number {
    return TILE * 2 ** zoom;
}

/** The view that has all of these on it. */
export function viewOf(points: readonly LatLon[], width: number, height: number): View {
    const spots = points.map(project);
    if (spots.length === 0) return { x: 0.5, y: 0.45, zoom: MIN_ZOOM };
    const xs = spots.map((s) => s.x);
    const ys = spots.map((s) => s.y);
    // Not Math.min(...xs): a walked line can have more points than a call can take.
    const least = (all: number[]) => all.reduce((a, b) => Math.min(a, b));
    const most = (all: number[]) => all.reduce((a, b) => Math.max(a, b));
    const [left, right, top, bottom] = [least(xs), most(xs), least(ys), most(ys)];
    const room = (span: number, px: number) =>
        span === 0 ? Infinity : Math.log2(Math.max(px, 40) / TILE / span);
    // The scale stands in the upper corner, and no name of a point should lie under it.
    const zoom = Math.min(room(right - left, width - 72), room(bottom - top, height - 112), ONE_PLACE);
    return { x: (left + right) / 2, y: (top + bottom) / 2, zoom: Math.max(zoom, MIN_ZOOM) };
}

/** How many metres a pixel is at the middle of a view. */
export function metresPerPixel({ y, zoom }: View): number {
    const { lat } = unproject({ x: 0, y });
    return (40_075_016.686 * Math.cos((lat * Math.PI) / 180)) / worldSize(zoom);
}

/** The largest of 1, 2, 5, 10, 20, 50 … that is not over the limit. */
export function roundBelow(limit: number): number {
    const ten = 10 ** Math.floor(Math.log10(limit));
    return ([5, 2].find((n) => n * ten <= limit) ?? 1) * ten;
}
