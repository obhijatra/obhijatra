// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Appearance, Calendar } from './types';

const CALENDARS: Record<string, Calendar> = {
    ethiopian: 'ethiopian',
    coptic: 'coptic',
    islamic: 'islamic',
    'bikram-sambat': 'bikram-sambat',
    myanmar: 'myanmar',
    persian: 'persian',
    buddhist: 'buddhist',
};

/** Splits on spaces, except inside brackets: `w2 search('fruits', 'matches', 'kind', /data/kind) minimal`. */
function split(text: string): string[] {
    const parts: string[] = [];
    let part = '';
    let depth = 0;
    let closing = '';
    for (const c of text) {
        if (closing !== '') closing = c === closing ? '' : closing;
        else if (depth > 0 && (c === '"' || c === "'")) closing = c;
        else if (c === '(') depth++;
        else if (c === ')') depth--;
        if (depth <= 0 && closing === '' && /\s/.test(c)) {
            if (part !== '') parts.push(part);
            part = '';
        } else {
            part += c;
        }
    }
    if (part !== '') parts.push(part);
    return parts;
}

function columnsOf(token: string): Appearance['columns'] {
    if (token === 'columns' || token === 'horizontal') return 'auto';
    if (token === 'columns-pack' || token === 'horizontal-compact') return 'pack';
    const fixed = /^(?:columns|compact|quickcompact)-(\d{1,2})$/.exec(token);
    if (fixed) return Math.min(Math.max(Number(fixed[1]), 1), 12);
    return token === 'compact' || token === 'quickcompact' ? 'auto' : null;
}

function pictureSource(has: (token: string) => boolean): Appearance['capture'] {
    if (has('annotate')) return 'annotate';
    if (has('draw')) return 'draw';
    if (has('signature')) return 'signature';
    if (has('new-front') || has('front') || has('selfie')) return 'front';
    return has('new') ? 'new' : null;
}

function rangeStyle(has: (token: string) => boolean): Appearance['range'] {
    if (has('rating')) return 'rating';
    if (has('picker')) return 'picker';
    return has('vertical') ? 'vertical' : null;
}

function datePart(has: (token: string) => boolean): Appearance['date'] {
    if (has('year')) return 'year';
    if (has('month-year')) return 'month-year';
    return has('no-calendar') ? 'spinner' : null;
}

function listPart(has: (token: string) => boolean): Appearance['list'] {
    if (has('list-nolabel')) return 'buttons';
    return has('label') ? 'labels' : null;
}

function keypad(has: (token: string) => boolean): Appearance['keypad'] {
    if (has('numbers-phone')) return 'phone';
    return has('numbers-decimal') ? 'decimal' : null;
}

function mapStyle(has: (token: string) => boolean): Appearance['map'] {
    if (has('placement-map')) return 'place';
    return has('maps') || has('map') ? 'show' : null;
}

/** Reads the appearance words of a question or group. Words it does not know stay in `others`. */
export function parseAppearance(text: string): Appearance {
    const tokens = split(text.trim());
    const plain = new Set(tokens.filter((t) => !t.includes('(')).map((t) => t.toLowerCase()));
    const used = new Set<string>();
    const has = (token: string): boolean => {
        if (plain.has(token)) used.add(token);
        return plain.has(token);
    };
    const withPrefix = (prefix: string): string | null => {
        const found = tokens.find((t) => t.toLowerCase().startsWith(prefix));
        if (found) used.add(found.toLowerCase());
        return found ?? null;
    };

    let columns: Appearance['columns'] = null;
    let width: number | null = null;
    let calendar: Calendar | null = null;
    for (const token of plain) {
        const columnCount = columnsOf(token);
        const grid = /^w(\d{1,2})$/.exec(token);
        if (columnCount !== null) columns = columnCount;
        if (grid) width = Math.min(Math.max(Number(grid[1]), 1), 12);
        if (CALENDARS[token]) calendar = CALENDARS[token];
        if (columnCount !== null || grid || CALENDARS[token]) used.add(token);
    }

    const search = withPrefix('search(');
    const appearance = {
        text,
        width,
        columns,
        calendar,
        quick: has('quick') || [...plain].some((t) => t.startsWith('quickcompact')),
        minimal: has('minimal'),
        autocomplete: [has('autocomplete'), has('search'), search !== null].includes(true),
        noButtons: [has('no-buttons'), [...plain].some((t) => /^(quick)?compact/.test(t))].includes(true),
        imageMap: has('image-map'),
        likert: has('likert'),
        list: listPart(has),
        map: mapStyle(has),
        multiline: has('multiline'),
        numbers: has('numbers'),
        keypad: keypad(has),
        url: has('url'),
        thousandsSeparator: has('thousands-sep') || has('thousand-sep'),
        masked: has('masked'),
        hidden: has('hidden-answer'),
        counter: has('counter'),
        bearing: has('bearing'),
        date: datePart(has),
        range: rangeStyle(has),
        noTicks: has('no-ticks'),
        capture: pictureSource(has),
        fieldList: has('field-list'),
        tableList: has('table-list'),
        external: withPrefix('ex:'),
        printer: withPrefix('printer:'),
        search,
    };
    const others = tokens.filter((t) => !used.has(t.toLowerCase()));
    return Object.freeze({ ...appearance, others });
}
