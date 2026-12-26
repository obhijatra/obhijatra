// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Days and times as the numbers that spreadsheets use for them; null for what is no day or time.

const DAY = 86_400_000;
/** Day 0 of spreadsheets, whose calendar is only right from March 1900. */
const ZERO = Date.UTC(1899, 11, 30);
const FIRST = Date.UTC(1900, 2, 1);

const ZONE = /(Z|[+-]\d{2}(:?\d{2})?)$/;
const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)(?::([0-5]\d)(?:\.(\d{1,3})\d*)?)?$/;

function clockMs(text: string): number | null {
    const m = CLOCK.exec(text.replace(ZONE, ''));
    if (!m) return null;
    const [h, min, s, ms] = [m[1], m[2], m[3] ?? 0, (m[4] ?? '0').padEnd(3, '0')].map(Number);
    return ((h! * 60 + min!) * 60 + s!) * 1000 + ms!;
}
function dayMs(text: string): number | null {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(text)) return null;
    const ms = Date.parse(`${text}T00:00:00Z`);
    if (Number.isNaN(ms) || !new Date(ms).toISOString().startsWith(text) || ms < FIRST) return null;
    return ms;
}

export function daySerial(text: string): string | null {
    const ms = dayMs(text);
    return ms === null ? null : String((ms - ZERO) / DAY);
}

export function clockSerial(text: string): string | null {
    const ms = clockMs(text);
    return ms === null ? null : (ms / DAY).toFixed(9);
}

/** The time that was on the collector's clock: spreadsheets know no time zones. */
export function momentSerial(text: string): string | null {
    const [day = '', clock] = text.split('T');
    const [d, c] = [dayMs(day), clock === undefined ? 0 : clockMs(clock)];
    return d === null || c === null ? null : String((d + c - ZERO) / DAY);
}
