// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Dates and times as JavaRosa reckons with them, so that a form gives the same results in the browser as in
 * ODK Collect: a date is a whole number of days since 1970 wherever the device is, and a time of day is a part
 * of a day.
 */

const DAY = 86_400_000;
const MINUTE = 60_000;

interface Moment {
    /** What calendar and clock show here, in milliseconds since they showed 1970. A time of day is in 1900. */
    readonly wall: number;
    /** The instant, in milliseconds since 1970 began in Greenwich. A time of day has none. */
    readonly at: number | null;
}

const DATE = /^(\d{4})-(\d{1,2})-(\d{1,2})$/;
const TIME = /^(\d{2}):(\d{2})(?::(\d{2})(\.\d+)?)?(Z|[-+]\d{2}(?::?\d{2})?)?$/;
const NUMBER = /^-?\d+(?:\.\d+)?$/;
const TIMES_ARE_IN = Date.UTC(1900, 0, 1);

/** Midnight of a day; null when there is no such day. */
function dayIn(text: string): number | null {
    const written = DATE.exec(text);
    if (!written) return null;
    const [year = 0, month = 0, day = 0] = written.slice(1).map(Number);
    const wall = Date.UTC(year, month - 1, day);
    const shown = new Date(wall);
    const exists = shown.getUTCFullYear() === year && shown.getUTCMonth() === month - 1;
    return exists && day > 0 ? wall : null;
}

/** Milliseconds since midnight, and how far the clock is ahead of Greenwich if the text says so. */
function timeIn(text: string): { time: number; ahead: number | null } | null {
    const [, hour, minute, second = 0, rest = 0, zone] = TIME.exec(text) ?? [];
    if (hour === undefined || Number(hour) > 23 || Number(minute) > 59 || Number(second) > 59) return null;
    const time = ((Number(hour) * 60 + Number(minute)) * 60 + Number(second)) * 1000;
    const [hours = 0, minutes = 0] = zone?.match(/\d{2}/g)?.map(Number) ?? [];
    const ahead = (hours * 60 + minutes) * (zone?.startsWith('-') ? -MINUTE : MINUTE);
    return { time: time + Math.trunc(Number(rest) * 1000), ahead: zone === undefined ? null : ahead };
}

/** The moment at which calendar and clock show this here. */
function shownAs(wall: number): Moment {
    const d = new Date(wall);
    const day = [d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()] as const;
    const time = [d.getUTCHours(), d.getUTCMinutes(), d.getUTCSeconds(), d.getUTCMilliseconds()] as const;
    return { wall, at: new Date(...day, ...time).getTime() };
}

function momentAt(at: number): Moment {
    const d = new Date(at);
    const minutes = Date.UTC(d.getFullYear(), d.getMonth(), d.getDate(), d.getHours(), d.getMinutes());
    return { wall: minutes + d.getSeconds() * 1000 + d.getMilliseconds(), at };
}

/** Reads `2026-12-26`, `2026-12-26T14:05:00.000+06:00` or `14:05:00`; null when it is something else. */
function read(text: string): Moment | null {
    const [first = '', second] = text.trim().split('T');
    const clock = timeIn(second ?? first);
    if (second === undefined && clock) return { wall: TIMES_ARE_IN + clock.time, at: null };
    const day = dayIn(first);
    if (day === null) return null;
    if (second === undefined) return shownAs(day);
    if (!clock) return null;
    const wall = day + clock.time;
    return clock.ahead === null ? shownAs(wall) : momentAt(wall - clock.ahead);
}

/** Days since 1970 by the calendar here. The difference of two moments with a time of day is what passed. */
function daysTo({ wall, at }: Moment): number {
    if (at === null) return (wall - TIMES_ARE_IN) / DAY;
    if (wall % DAY === 0) return wall / DAY;
    return (at - new Date(1970, 0, 1).getTime()) / DAY;
}

/** `1e1` is a code and no number. A very small or a very large result has a sign there: `1e-7`, `1e+21`. */
function otherNumber(text: string): number {
    return /^-?(?:\d*\.?\d+|\d+\.|\d(?:\.\d+)?e[-+]\d+)$/.test(text) ? Number(text) : NaN;
}

/** The number a text stands for; a date is its days since 1970. NaN when it stands for none. */
export function numberIn(text: string): number {
    // The engine asks this of every value that a rule reads, and most are plain numbers.
    if (NUMBER.test(text)) return Number(text);
    const moment = read(text);
    return moment ? daysTo(moment) : otherNumber(text.trim().replace(',', '.'));
}

const numberOf = (given: string | number): number => (typeof given === 'number' ? given : numberIn(given));

/**
 * What a rule gives, as a moment. A whole number is that day here. JavaRosa counts any other number from 1970
 * in Greenwich, as `decimal-date-time()` does, and a whole one too when hours are asked for.
 */
function momentOf(given: string | number, hours: boolean): Moment | null {
    const written = typeof given === 'string' ? read(given) : null;
    if (written) return written;
    const days = numberOf(given);
    const moment = Number.isInteger(days) && !hours ? shownAs(days * DAY) : momentAt(Math.trunc(days * DAY));
    return Number.isNaN(new Date(moment.wall).getTime()) ? null : moment;
}

const shown = (wall: number): string => new Date(wall).toISOString();

/** `2026-12-26`; empty for what is no date. */
export function dateText(given: string | number): string {
    const written = typeof given === 'string' ? read(given) : null;
    const moment = written ?? momentOf(Math.trunc(numberOf(given)), false);
    return moment && moment.at !== null ? shown(moment.wall).slice(0, 10) : '';
}

function textOf({ wall, at }: Moment): string {
    if (at === null) return '';
    const ahead = Math.round((wall - at) / MINUTE);
    const zone = [Math.abs(ahead) / 60, Math.abs(ahead) % 60].map((n) => padded(Math.trunc(n))).join(':');
    return `${shown(wall).slice(0, -1)}${ahead < 0 ? '-' : '+'}${zone}`;
}

/** `2026-12-26T14:05:00.000+06:00`; empty for what is no date. */
export function dateTimeText(given: string | number): string {
    const moment = momentOf(given, true);
    return moment ? textOf(moment) : '';
}

export const nowText = (): string => textOf(momentAt(Date.now()));

/** Days since 1970 began in Greenwich, with the time of day. */
export function decimalDateTime(given: string | number): number {
    const moment = typeof given === 'string' ? read(given) : null;
    if (!moment) return numberOf(given);
    return moment.at === null ? NaN : moment.at / DAY;
}

/** The time of day as a part of the day: noon is 0.5. */
export function decimalTime(given: string | number): number {
    const moment = typeof given === 'string' ? read(given) : null;
    if (moment) return (((moment.wall % DAY) + DAY) % DAY) / DAY;
    const days = numberOf(given);
    return days - Math.floor(days);
}

const padded = (n: number, length = 2): string => String(n).padStart(length, '0');

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

const CODES: Record<string, (d: Date) => string> = {
    '%Y': (d) => padded(d.getUTCFullYear(), 4),
    '%y': (d) => padded(d.getUTCFullYear(), 4).slice(2),
    '%m': (d) => padded(d.getUTCMonth() + 1),
    '%n': (d) => String(d.getUTCMonth() + 1),
    '%b': (d) => MONTHS[d.getUTCMonth()] ?? '',
    '%d': (d) => padded(d.getUTCDate()),
    '%e': (d) => String(d.getUTCDate()),
    '%a': (d) => DAYS[d.getUTCDay()] ?? '',
    '%H': (d) => padded(d.getUTCHours()),
    '%h': (d) => String(d.getUTCHours()),
    '%M': (d) => padded(d.getUTCMinutes()),
    '%S': (d) => padded(d.getUTCSeconds()),
    '%3': (d) => padded(d.getUTCMilliseconds(), 3),
};

/** `format-date()` and `format-date-time()`, which are one function in JavaRosa. */
export function formatMoment(given: string | number, format: string): string {
    const moment = momentOf(given, /%[HhMS3]/.test(format));
    if (!moment) return '';
    const day = new Date(moment.wall);
    return format.replace(/%[YymnbdeaHhMS3]/g, (code) => CODES[code]?.(day) ?? code);
}
