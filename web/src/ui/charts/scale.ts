// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** The next of 1, 2, 5, 10, 20, 50 and so on. */
function roundUp(n: number): number {
    const power = 10 ** Math.floor(Math.log10(n));
    // A hair of room, so that 0.1 + 0.2 does not count as more than 0.3.
    return [1, 2, 5, 10].map((s) => s * power).find((s) => s >= n * 0.999999)!;
}

/** Round numbers from 0 to at least `max`, about `count` of them: 0, 20, 40, 60. */
export function ticks(max: number, count = 4): number[] {
    if (!(max > 0)) return [0, 1];
    // Counts of people and records have no half ticks.
    const step = Math.max(1, roundUp(max / count));
    const out = [0];
    while (out.at(-1)! < max) out.push(Number((out.at(-1)! + step).toPrecision(12)));
    return out;
}

export interface Bin {
    from: number;
    to: number;
    count: number;
}

/** Sorts numbers into bins of equal, round width. The last bin includes its upper edge. */
export function bins(values: readonly number[], count = 10): Bin[] {
    const real = values.filter(Number.isFinite);
    if (!real.length) return [];
    let min = Infinity;
    let max = -Infinity;
    for (const v of real) {
        if (v < min) min = v;
        if (v > max) max = v;
    }
    if (min === max) return [{ from: min, to: max, count: real.length }];
    const step = roundUp((max - min) / count);
    const start = Math.floor(min / step);
    const number = Math.max(1, Math.ceil(max / step - 1e-9) - start);
    const edge = (i: number) => Number(((start + i) * step).toPrecision(12));
    const out = Array.from({ length: number }, (_, i) => ({ from: edge(i), to: edge(i + 1), count: 0 }));
    for (const v of real) out[Math.min(number - 1, Math.floor(v / step + 1e-9) - start)]!.count++;
    return out;
}

/** A bar whose far end is rounded and whose foot stands square on the axis. */
export function barAcross(width: number, height: number, radius = 4): string {
    const r = Math.min(radius, width, height / 2);
    return `M0 0H${width - r}q${r} 0 ${r} ${r}V${height - r}q0 ${r} ${-r} ${r}H0Z`;
}

export function barUp(x: number, top: number, width: number, bottom: number, radius = 4): string {
    const r = Math.max(0, Math.min(radius, width / 2, bottom - top));
    return `M${x} ${bottom}V${top + r}q0 ${-r} ${r} ${-r}H${x + width - r}q${r} 0 ${r} ${r}V${bottom}Z`;
}
