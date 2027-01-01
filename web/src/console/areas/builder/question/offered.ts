// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Item } from '../model/outline';
import type { TypeInfo } from '../model/types';
import { MEDIA } from './media';

// Which fields an item has, and in which order. What its type has no field for, but its row says all the same, stands
// in "Other columns".

export type Setting =
    | 'required'
    | 'scale'
    | 'times'
    | 'relevant'
    | 'constraint'
    | 'calculation'
    | 'default'
    | 'look'
    | 'parameters'
    | 'media'
    | 'guidance'
    | 'read_only'
    | 'trigger';

/** The columns that a setting shows; the first one names it. */
export const COLUMNS: Readonly<Record<Setting, readonly string[]>> = {
    required: ['required', 'required_message'],
    scale: ['parameters'],
    times: ['repeat_count'],
    relevant: ['relevant'],
    constraint: ['constraint', 'constraint_message'],
    calculation: ['calculation'],
    default: ['default'],
    look: ['appearance'],
    parameters: ['parameters'],
    media: ['big-image', 'autoplay'],
    guidance: ['guidance_hint'],
    read_only: ['read_only'],
    trigger: ['trigger'],
};

/** What nobody has to look for: these are open from the beginning. */
const EVERYDAY: ReadonlySet<Setting> = new Set(['required', 'scale', 'times']);
export const isEveryday = (setting: Setting): boolean => EVERYDAY.has(setting);

/** Types whose answer is a file or only a tick: there is nothing to accept, to work out or to fill in before. */
const PLAIN = new Set(['image', 'audio', 'video', 'file', 'acknowledge']);

export function settingsOf(item: Item, info: TypeInfo, has: (column: string) => boolean): Setting[] {
    if (item.kind === 'stray') return [];
    if (item.kind === 'block') return ['required', 'relevant'];
    if (item.kind === 'group') return ['relevant', 'look'];
    if (item.kind === 'repeat') return ['times', 'relevant', 'look'];
    const look = info.looks.length || has('appearance') ? (['look'] as const) : [];
    const parameters =
        info.type !== 'range' && (info.parameters.length || has('parameters'))
            ? (['parameters'] as const)
            : [];
    const media = MEDIA.some(has) || has('big-image') || has('autoplay') ? (['media'] as const) : [];
    if (!info.asks) {
        if (info.type === 'calculate') return ['relevant', ...parameters, 'trigger'];
        if (info.type === 'hidden') return ['relevant', 'calculation', 'default', ...parameters];
        const trigger = info.type === 'background-geopoint' || has('trigger') ? (['trigger'] as const) : [];
        return [...parameters, ...trigger];
    }
    if (!info.answers) return ['relevant', ...look, ...parameters, ...media, 'guidance'];
    const plain = PLAIN.has(info.type);
    const all: Setting[] = [
        'required',
        ...(info.type === 'range' ? (['scale'] as const) : []),
        'relevant',
        ...(plain && !has('constraint') ? [] : (['constraint'] as const)),
        ...(plain && !has('calculation') ? [] : (['calculation'] as const)),
        ...(plain && !has('default') ? [] : (['default'] as const)),
        ...look,
        ...parameters,
        ...media,
        'guidance',
        'read_only',
        ...(has('calculation') || has('trigger') ? (['trigger'] as const) : []),
    ];
    return all;
}

/** Every column that has a field somewhere for this item, in the question itself or in its settings. */
export function columnsShown(item: Item, info: TypeInfo, settings: readonly Setting[]): ReadonlySet<string> {
    const fields = settings.flatMap((setting) => COLUMNS[setting]);
    if (item.kind === 'stray') return new Set();
    // The lines of a block stand in its table as a whole.
    if (item.kind === 'block') return new Set(['name', ...fields]);
    const inQuestion =
        item.kind === 'group' || item.kind === 'repeat'
            ? ['label', ...MEDIA]
            : item.kind === 'question' && info.asks
              ? ['label', 'hint', ...MEDIA, ...(info.family === 'choice' ? ['choice_filter'] : [])]
              : info.type === 'calculate'
                ? ['calculation']
                : [];
    return new Set(['type', 'name', ...inQuestion, ...fields]);
}
