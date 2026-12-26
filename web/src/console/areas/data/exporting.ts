// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Field } from '@/lib/api/types.gen';
import { type Shape, sortOf } from './shape';

// The choices for an export, and which of them mean something for each kind of file.

export type Format = 'xlsx' | 'csv' | 'media' | 'spss' | 'stata' | 'geojson' | 'kml' | 'json' | 'ndjson';

const always = () => true;
const withPlaces = (shape: Shape) => shape.ofSort('place', 'line').length > 0;

/** `here` marks what this browser can make by itself for an end-to-end encrypted form. */
export const FORMATS: { value: Format; fits: (shape: Shape) => boolean; here?: boolean }[] = [
    { value: 'xlsx', fits: always, here: true },
    { value: 'csv', fits: always, here: true },
    { value: 'media', fits: (shape) => shape.ofSort('file').length > 0, here: true },
    { value: 'spss', fits: always },
    { value: 'stata', fits: always },
    { value: 'geojson', fits: withPlaces },
    { value: 'kml', fits: withPlaces },
    { value: 'json', fits: always },
    { value: 'ndjson', fits: always },
];
/** What most people need; the others are behind a button. */
export const FIRST_FORMATS: readonly Format[] = ['xlsx', 'csv', 'media'];

interface Rules {
    /** Headings and answers in words or codes, groups, and a column for each choice. */
    look?: boolean;
    language?: boolean;
    /** Columns about the record itself. */
    system?: boolean;
    /** The mark at the beginning of a file that Excel needs. */
    mark?: boolean;
}
const TABLE: Rules = { look: true, language: true, system: true };
const RULES: Record<Format, Rules> = {
    xlsx: TABLE,
    csv: { ...TABLE, mark: true },
    media: {},
    // They take the names as they are and carry the words as labels.
    spss: { language: true, system: true },
    stata: { language: true, system: true },
    geojson: TABLE,
    kml: TABLE,
    json: { system: true },
    ndjson: { system: true },
};
export const rulesOf = (format: Format): Rules => RULES[format];

/** The questions that can be chosen. The IDs in the block "meta" are among the facts about a record. */
export const wantedOf = (shape: Shape, format: Format): Field[] =>
    shape.fields.filter(
        (f) =>
            f.kind === 'value' &&
            !f.path.startsWith('meta/') &&
            !(f.read_only && !f.calculated && !f.meta) &&
            (format !== 'media' || sortOf(f) === 'file'),
    );

export interface Choice {
    format: Format;
    headers: 'labels' | 'names';
    values: 'labels' | 'names';
    language: string;
    split: boolean;
    groups: boolean;
    system: boolean;
    bom: boolean;
    /** Null means every question, also those that a later version of the form adds. */
    fields: string[] | null;
}

const key = (form: string) => `obhijatra.export.${form}`;

/** What was chosen for this form in this browser the last time. */
export function keptChoice(form: string, shape: Shape): Choice {
    const first: Choice = {
        format: 'xlsx',
        headers: 'labels',
        values: 'labels',
        language: shape.language,
        split: false,
        groups: false,
        system: true,
        bom: true,
        fields: null,
    };
    let kept: Partial<Choice> = {};
    try {
        kept = JSON.parse(localStorage.getItem(key(form)) ?? '{}');
    } catch {
        // The usual choices do as well.
    }
    const all = { ...first, ...kept };
    if (!(all.format in RULES)) all.format = first.format;
    if (!shape.languages.includes(all.language)) all.language = first.language;
    if (all.fields) all.fields = all.fields.filter((p) => shape.field(p));
    return all;
}

export function keepChoice(form: string, choice: Choice): void {
    try {
        localStorage.setItem(key(form), JSON.stringify(choice));
    } catch {
        // Only a convenience.
    }
}
