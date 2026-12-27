// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * The letters of India and Bangladesh with a dot below that NFC takes apart, although a keyboard has a key for
 * them: Unicode's composition exclusions for these scripts, by what NFC makes of them.
 */
const dotted = new Map(
    Array.from(
        '\u0958\u0959\u095A\u095B\u095C\u095D\u095E\u095F\u09DC\u09DD\u09DF' +
            '\u0A33\u0A36\u0A59\u0A5A\u0A5B\u0A5E\u0B5C\u0B5D',
        (letter) => [letter.normalize('NFC'), letter],
    ),
);

/**
 * Text in the one form in which it is kept (contracts/xform-profile.md, section 3), because the same word can be
 * typed in ways that look alike: NFC, but with য় and its like as one sign.
 */
export const composed = (text: string): string =>
    text.normalize('NFC').replace(/[^][\u093C\u09BC\u0A3C\u0B3C]/g, (two) => dotted.get(two) ?? two);

/** Text for a search, to which neither capitals nor the way a letter was typed matter. ড finds ড় as well. */
export const plain = (text: string): string => text.normalize('NFC').toLocaleLowerCase();

/** Whether a text holds what somebody typed into a search. */
export const matches = (text: string, search: string): boolean => plain(text).includes(plain(search.trim()));
