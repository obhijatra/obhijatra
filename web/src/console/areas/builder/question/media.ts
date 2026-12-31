// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { fitted, namedElsewhere, type Own } from '../model/files';
import { languagesOf } from '../model/languages';
import type { Item } from '../model/outline';
import { setValue, textFor } from '../model/questions';
import type { Session } from '../session';

// Pictures, sounds and films of a question. In a form with languages the converter gives a file that stands in a column
// without a language to the main one alone, or to a language of its own that nobody chooses. So a file that is meant
// for everybody stands in the column of each.

export const MEDIA = ['image', 'audio', 'video'] as const;
export type Medium = (typeof MEDIA)[number] | 'big-image';

/** all: the same in every language; main: seen only in the main one; each: every language has its own or none. */
export type For = 'all' | 'main' | 'each';

/** The languages by their names; null is wording without one. */
const namesOf = (book: Workbook): (string | null)[] => languagesOf(book).map(({ name }) => name);

export function mediumFor(book: Workbook, item: Item, key: Medium): For {
    const names = namesOf(book);
    const own = names.map((name) => textFor(book, item, key, name));
    if (own.some((file) => file !== own[0])) return 'each';
    return !own[0] && names.length > 1 && textFor(book, item, key, null) ? 'main' : 'all';
}

/** The file that people see in this language. */
export const fileFor = (book: Workbook, item: Item, key: Medium, language: string | null): string =>
    textFor(book, item, key, language) ||
    (namesOf(book).includes(null) ? '' : textFor(book, item, key, null));

/** The same file in all languages; an empty name takes it away everywhere. */
export function setForAll(book: Workbook, id: number, key: Medium, file: string): Workbook {
    const names = namesOf(book);
    // First the new ones: a column that nobody needs any more would otherwise not show where they belong.
    const next = names.reduce((b, name) => setValue(b, id, key, file, name), book);
    return names.includes(null) ? next : setValue(next, id, key, '', null);
}

/** Another file in one language; the others keep what they have now. */
export function setForOne(
    book: Workbook,
    item: Item,
    key: Medium,
    file: string,
    language: string | null,
): Workbook {
    const names = namesOf(book);
    const kept = names.map(
        (name) => [name, name === language ? file : fileFor(book, item, key, name)] as const,
    );
    const next = kept.reduce((b, [name, its]) => setValue(b, item.id, key, its, name), book);
    return names.includes(null) ? next : setValue(next, item.id, key, '', null);
}

const FILE: Record<Medium, RegExp> = {
    image: /\.(?:jpe?g|png|gif|webp|svg|bmp)$/i,
    'big-image': /\.(?:jpe?g|png|gif|webp|svg|bmp)$/i,
    audio: /\.(?:mp3|m4a|aac|wav|ogg|oga|opus|flac|amr)$/i,
    video: /\.(?:mp4|m4v|webm|3gp|mov|mkv|ogv)$/i,
};
export const fits = (key: Medium, name: string): boolean => FILE[key].test(name);

type Taken = readonly { name: string; file?: File }[];
const isAmong = (all: Taken, name: string) => all.some((x) => x.name === name);

/**
 * The names that a new picture, sound or film cannot have, or it would show up in another place as well: those of all
 * files that the form has or had, and those for which other cells ask, also after undoing.
 */
export const takenNames = (
    { files, had }: Pick<Session, 'files' | 'had'>,
    states: readonly Workbook[],
    own: Own,
): Taken => [...files, ...[...had.keys(), ...namedElsewhere(states, own)].map((name) => ({ name }))];

/** The file under a name that a cell can say, and that is not taken: telephones call every photo "image.jpg". */
export function named(file: File, there: Taken, isTaken = (name: string) => isAmong(there, name)): File {
    const [stem, end] = fitted(file.name);
    const own = stem + end;
    const { type, lastModified } = file;
    const as = (name: string) => (name === file.name ? file : new File([file], name, { type, lastModified }));
    const same = there.find((x) => x.name === own)?.file;
    if (!isTaken(own) || (same?.size === file.size && same.lastModified === lastModified)) return as(own);
    let n = 2;
    while (isTaken(`${stem}_${n}${end}`)) n++;
    return as(`${stem}_${n}${end}`);
}
