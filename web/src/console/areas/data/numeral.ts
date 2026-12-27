// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Which texts are numbers, with the same meaning as the server's (package numeral in server/): a
// filter, a chart and an export must agree. JavaRosa writes ten million as 1.0E7.

const NUMBER = /^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?0*\d{1,2})?$/;
const LONGEST = 100;

export const isNumber = (text: string): boolean => text.length <= LONGEST && NUMBER.test(text);

/**
 * Numbers that would not look the same as one, and so are codes: 007, 1.50, +880 and 12E4. Java, which works
 * out 1.0E7, always writes a point.
 */
const CODE = /^(\+.*|-?0\d.*|[^.]*[eE].*|[^eE]*\.[^eE]*0)$/;
export const isCode = (number: string): boolean => CODE.test(number);

/** Whether the value of a text counts and not how it is written. Codes are not like that, nor long numbers. */
export const isAmount = (text: string): boolean => text.length <= 15 && isNumber(text) && !isCode(text);

/** Whether a person reads a text as a number: also the long result of a division, but not a long code. */
export const isRead = (text: string): boolean =>
    isNumber(text) && !isCode(text) && (text.length <= 15 || text.includes('.'));

/** Writes a number the way every program reads it, without losing a digit: 1.0E7 as 10000000, .5 as 0.5. */
export function plain(text: string): string {
    if (!isNumber(text)) return text;
    const [, sign, whole = '', part = '', moved] = /^([+-]?)(\d*)\.?(\d*)(?:[eE](.*))?$/.exec(text)!;
    const point = whole.length + Number(moved ?? 0);
    const digits = `${'0'.repeat(Math.max(0, 1 - point))}${whole}${part}`.padEnd(point, '0');
    const at = Math.max(1, point);
    let rest = digits.slice(at);
    if (moved) rest = rest.replace(/0+$/, '');
    const out = digits.slice(0, at).replace(/^0+(?=\d)/, '') + (rest && `.${rest}`);
    return sign === '-' && /[1-9]/.test(out) ? `-${out}` : out;
}
