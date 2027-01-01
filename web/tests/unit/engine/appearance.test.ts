// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { parseAppearance } from '@/engine/appearance';
import type { Appearance } from '@/engine/types';

describe('appearance', () => {
    it.each<[string, Partial<Appearance>]>([
        ['numbers', { numbers: true }],
        ['numbers numbers-decimal', { numbers: true, keypad: 'decimal' }],
        ['numbers numbers-phone', { numbers: true, keypad: 'phone' }],
        ['multiline', { multiline: true }],
        ['url', { url: true }],
        ['masked', { masked: true }],
        ['thousands-sep', { thousandsSeparator: true }],
        ['bearing', { bearing: true }],
        ['counter', { counter: true }],
        ['hidden-answer', { hidden: true }],
        ['vertical no-ticks', { range: 'vertical', noTicks: true }],
        ['picker', { range: 'picker' }],
        ['rating', { range: 'rating' }],
        ['new', { capture: 'new' }],
        ['new-front', { capture: 'front' }],
        ['front', { capture: 'front' }],
        ['annotate', { capture: 'annotate' }],
        ['draw', { capture: 'draw' }],
        ['signature', { capture: 'signature' }],
        ['no-calendar', { date: 'spinner' }],
        ['month-year', { date: 'month-year' }],
        ['year', { date: 'year' }],
        ['ethiopian', { calendar: 'ethiopian' }],
        ['coptic', { calendar: 'coptic' }],
        ['islamic', { calendar: 'islamic' }],
        ['bikram-sambat', { calendar: 'bikram-sambat' }],
        ['myanmar', { calendar: 'myanmar' }],
        ['persian', { calendar: 'persian' }],
        ['buddhist month-year', { calendar: 'buddhist', date: 'month-year' }],
        ['placement-map', { map: 'place' }],
        ['maps', { map: 'show' }],
        ['minimal', { minimal: true }],
        ['autocomplete', { autocomplete: true }],
        ['minimal search', { minimal: true, autocomplete: true, search: null }],
        ['quick', { quick: true }],
        ['columns', { columns: 'auto' }],
        ['columns-3 quick', { columns: 3, quick: true }],
        ['columns-pack', { columns: 'pack' }],
        ['columns-99', { columns: 12 }],
        ['no-buttons columns-2', { noButtons: true, columns: 2 }],
        ['image-map', { imageMap: true }],
        ['likert', { likert: true }],
        ['label', { list: 'labels' }],
        ['list-nolabel', { list: 'buttons' }],
        ['field-list', { fieldList: true }],
        ['table-list', { tableList: true }],
        ['w4 multiline', { width: 4, multiline: true }],
        // Words of older forms.
        ['compact-2', { columns: 2, noButtons: true }],
        ['quickcompact', { columns: 'auto', noButtons: true, quick: true }],
        ['horizontal', { columns: 'auto' }],
        ['horizontal-compact', { columns: 'pack' }],
        ['', {}],
    ])('%s', (text, expected) => {
        const read = parseAppearance(text);
        const unasked = parseAppearance('');
        expect(read).toEqual({ ...unasked, text, ...expected });
    });

    it('keeps together what is in brackets', () => {
        const search = "search('a (b)', 'matches', 'kind', /data/kind)";
        expect(parseAppearance(`w2 ${search} minimal`)).toMatchObject({
            width: 2,
            search,
            minimal: true,
            others: [],
        });
        const app = "ex:org.example.app(name='a b', n=1)";
        expect(parseAppearance(app)).toMatchObject({ external: app, others: [] });
    });

    it('keeps words it does not know', () => {
        expect(parseAppearance('Minimal my-own')).toMatchObject({ minimal: true, others: ['my-own'] });
        expect(parseAppearance('broken(').others).toEqual(['broken(']);
    });
});
