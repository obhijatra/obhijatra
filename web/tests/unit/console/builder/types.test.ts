// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { addQuestion, canChangeType, changeType, setValue } from '@/console/areas/builder/model/questions';
import { withValue } from '@/console/areas/builder/model/sheets';
import {
    infoOf,
    looksFor,
    looksIn,
    parametersFor,
    parametersIn,
    TYPES,
    type TypeInfo,
} from '@/console/areas/builder/model/types';
import { parseAppearance } from '@/engine/appearance';
import bn from '../../../../../strings/builder_question.bn.json';
import en from '../../../../../strings/builder_question.en.json';
import { startInNode } from '../../converter/node-runtime';

const all = [...TYPES.values()];
const { runtime } = await startInNode();

/** Ours; the engine leaves them to the screens for filling in. */
const OWN = ['bangla', 'keep-location'];
const word = (text: string) => text.toLowerCase().replace(/[^a-z0-9]+/g, '_');
const known = (type: TypeInfo) => type.family !== 'structure' || /^begin_(group|repeat)$/.test(type.type);

const end = { parent: null, before: null };
const listFor = (type: string) => (type.endsWith('_from_file') ? 'towns.csv' : '');
/** What an item needs besides its type, before a form with it is right. */
function filled(book: Workbook, id: number): Workbook {
    const { type } = outlineOf(book).byId.get(id)!;
    const needs: Record<string, [string, string]> = {
        calculate: ['calculation', '1 + 1'],
        'background-geopoint': ['trigger', '${what_is_your_name}'],
    };
    const lists = book.sheets.find((sheet) => sheet.role === 'choices')?.rows ?? [];
    const named = lists.reduce((b, _, i) => {
        const coded = withValue(b, 'choices', i, 'name', `c${i}`);
        return withValue(coded, 'choices', i, 'label', `Choice ${i}`);
    }, book);
    if (type.startsWith('begin_'))
        return addQuestion(named, 'text', { parent: id, before: null }, { label: 'Inside' }).book;
    return needs[type] ? setValue(named, id, ...needs[type]) : named;
}
/** A form with one question of this type and what else it needs, made with nothing but the builder. */
function formWith(type: string, values: Record<string, string> = {}): Workbook {
    const empty: Workbook = { schema: 'obhijatra-workbook/1', sheets: [] };
    const first = addQuestion(empty, 'text', end, { label: 'What is your name?' });
    const { book, id } = addQuestion(first.book, type, end, { label: 'Next', list: listFor(type) });
    return Object.entries(values).reduce((b, [key, text]) => setValue(b, id, key, text), filled(book, id));
}
const convert = (book: Workbook) =>
    runtime.convertModel(book, { fileName: 'one.xlsx', files: ['towns.csv'], today: '2026-12-27' });

describe.each(all.filter(known).filter(({ type }) => type !== 'select_one_external'))('$type', (info) => {
    it('can be made with the builder alone', () => {
        const { ok, problems } = convert(formWith(info.type));
        expect(problems).toEqual([]);
        expect(ok).toBe(true);
    });
    it('can be given to a question that is there', () => {
        const { book, id } = addQuestion(formWith('text'), 'integer', end, { label: 'How many?' });
        const allowed = canChangeType(outlineOf(book).byId.get(id)!, info.type);
        expect(allowed).toBe(info.family !== 'structure');
        if (!allowed) return;
        const next = changeType(book, id, info.type, listFor(info.type));
        expect(convert(filled(next, id)).problems).toEqual([]);
    });
    it('has only looks that the converter and the screens for filling in know', () => {
        for (const { value, also = [] } of info.looks) {
            for (const look of [value, ...also.map((other) => `${value} ${other}`)]) {
                expect(parseAppearance(look).others.filter((x) => !OWN.includes(x))).toEqual([]);
                if (value === 'table-list') continue; // It is for groups of questions with the same choices only.
                const { problems, warnings } = convert(formWith(info.type, { appearance: look }));
                expect(problems).toEqual([]);
                expect(warnings.filter(({ code }) => code === 'appearance_unknown')).toEqual([]);
            }
            for (const other of also)
                expect(info.looks.find((look) => look.value === other)?.also).toContain(value);
        }
    });
    it('has only parameters that the converter takes', () => {
        const values: Record<string, string> = {
            tick_labelset: '',
            'reference-geometry': '',
            seed: 'randomize=true seed=5',
            app: 'app=org.example.camera',
            step: 'step=2',
            placeholder: 'placeholder=3',
        };
        for (const { name, kind, values: choices = [] } of info.parameters) {
            // The three about locations belong together.
            const location = 'location-priority=balanced location-min-interval=10 location-max-age=60';
            const written = choices.length
                ? choices.map((value) => `${name}=${value}`)
                : [
                      values[name] ??
                          `${name}=${kind === 'yes_no' ? 'true' : kind === 'number' ? '5' : 'code'}`,
                  ];
            for (const text of written.filter(Boolean)) {
                const parameters = name.startsWith('location-')
                    ? location.replace(/^\S+/, name === 'location-priority' ? text : '$&')
                    : text;
                expect(convert(formWith(info.type, { parameters })).problems).toEqual([]);
            }
        }
    });
});

it('would notice a parameter that the converter refuses', () => {
    expect(convert(formWith('audio', { parameters: 'quality=perfect' })).problems).toHaveLength(1);
    const { warnings } = convert(formWith('text', { appearance: 'glitter' }));
    expect(warnings.map(({ code }) => code)).toContain('appearance_unknown');
});

it('has wording for every type, look and parameter, and none that nothing uses', () => {
    const keys = [
        ...all.flatMap(({ type, family }) => [
            `type_${word(type)}`,
            `type_${word(type)}_text`,
            `family_${family}`,
        ]),
        'family_other',
        ...all.flatMap(({ looks }) => looks.map(({ value }) => `look_${word(value)}`)),
        ...all.flatMap(({ parameters }) =>
            parameters.flatMap(({ name, values = [] }) => [
                `parameter_${word(name)}`,
                ...values.map((value) => `parameter_${word(name)}_${word(value)}`),
            ]),
        ),
    ].sort();
    const own = (strings: object) =>
        Object.keys(strings)
            .filter((key) => /^(type|look|family|parameter)_/.test(key))
            .sort();
    expect(own(en)).toEqual([...new Set(keys)]);
    expect(own(bn)).toEqual(own(en));
});

describe('looks and parameters as they are written', () => {
    it('reads them as the engine and the converter do', () => {
        expect(looksIn("w1  search('towns', 'matches (a b)', 'k', ${k}) minimal")).toEqual([
            'w1',
            "search('towns', 'matches (a b)', 'k', ${k})",
            'minimal',
        ]);
        expect(looksIn('')).toEqual([]);
        expect([...parametersIn('Start=1; end=${b} , step=0.5')]).toEqual([
            ['start', '1'],
            ['end', '${b}'],
            ['step', '0.5'],
        ]);
    });
    it('keeps for another type what it knows and what nobody knows, letter for letter when nothing goes', () => {
        expect(looksFor('  minimal   w3', 'select_multiple')).toBe('  minimal   w3');
        expect(looksFor('compact-3 w3 quick', 'select_multiple')).toBe('compact-3 w3');
        expect(looksFor("search('a', 'b') my-look", 'integer')).toBe('my-look');
        expect(looksFor('multiline', 'speed violations count')).toBe('');
        expect(parametersFor('randomize=true,seed=5', 'rank')).toBe('randomize=true,seed=5');
        expect(parametersFor('quality=low x=1', 'image')).toBe('x=1');
    });
});

it('knows an unknown type by its own name', () => {
    const info = infoOf({ type: 'speed violations count', kind: 'question' });
    expect(info).toMatchObject({ type: 'speed violations count', family: 'other', answers: true, looks: [] });
    expect(infoOf({ type: 'speed violations count', kind: 'question' })).toBe(info);
    expect(infoOf({ type: 'end_group', kind: 'stray' })).toMatchObject({ family: 'other', answers: false });
    expect(infoOf({ type: 'begin_kobomatrix', kind: 'block' }).family).toBe('structure');
});
