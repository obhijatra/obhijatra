// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { pictureHeaders, picturesIn, setPicture } from '@/console/areas/builder/choices/shown';
import { listsOf, wordingOf } from '@/console/areas/builder/model/choices';
import { book, sheet, table } from './forms';

const [EN, BN] = ['English (en)', 'বাংলা (bn)'];
const crops = (headers: string, row: string[]) =>
    book(sheet('survey', 'type | name', [['select_one crops', 'q']]), sheet('choices', headers, [row]));
const first = (form: ReturnType<typeof crops>) => listsOf(form).get('crops')!.choices[0]!;
const choices = (form: ReturnType<typeof crops>) => table(form, 'choices');

describe('The picture of a choice', () => {
    const plain = crops('list_name | name | label', ['crops', 'rice', 'Rice']);
    const two = crops(`list_name | name | label::${EN} | label::${BN}`, ['crops', 'rice', 'Rice', 'ধান']);

    it('has one column in a form without languages, and one for each language in others', () => {
        expect(choices(setPicture(plain, first(plain).id, 'rice.png', null))).toEqual([
            'list_name | name | label | image',
            'crops | rice | Rice | rice.png',
        ]);
        const next = setPicture(two, first(two).id, 'rice.png', BN);
        expect(choices(next)[0]).toContain(`image::${EN}`);
        for (const language of [EN, BN]) expect(picturesIn(next, language)(0)).toBe('rice.png');
        expect(pictureHeaders(next, [0], EN)).toEqual(['image', `image::${EN}`, `image::${BN}`]);
        const none = setPicture(next, first(next).id, '', EN);
        for (const language of [EN, BN]) expect(picturesIn(none, language)(0)).toBe('');
    });

    it('is given to every language when it stood in a column that only one of them reads', () => {
        const old = crops(`list_name | name | label::${EN} | label::${BN} | image`, [
            'crops',
            'rice',
            'Rice',
            'ধান',
            'rice.png',
        ]);
        expect(picturesIn(old, BN)(0)).toBe('rice.png');
        const next = setPicture(old, first(old).id, 'paddy.png', EN);
        expect(wordingOf(next, 0, 'image', null)).toBe('');
        for (const language of [EN, BN]) expect(picturesIn(next, language)(0)).toBe('paddy.png');
    });

    it('stays another one where languages have different ones, and all are in sight', () => {
        const old = crops(`list_name | name | label::${EN} | label::${BN} | image::${EN} | image::${BN}`, [
            'crops',
            'rice',
            'Rice',
            'ধান',
            'rice.png',
            'ধান.png',
        ]);
        const next = setPicture(old, first(old).id, 'paddy.png', EN);
        expect(picturesIn(next, EN)(0)).toBe('paddy.png');
        expect(picturesIn(next, BN)(0)).toBe('ধান.png');
        expect(pictureHeaders(next, [0], EN)).toEqual(['image', `image::${EN}`]);
    });
});
