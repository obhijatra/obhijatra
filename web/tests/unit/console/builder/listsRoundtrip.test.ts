// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The same as roundtrip.test.ts, for all that is not a question: choices, languages, settings and shared lists, in every
// sample of the converter, also those with mistakes in them.

import { describe, expect, it } from 'vitest';
import type { SheetRole, Workbook } from '@/converter/types';
import {
    addChoice,
    choiceOf,
    copyList,
    isListName,
    listsOf,
    moveChoice,
    newList,
    removeChoices,
    removeList,
    renameChoice,
    renameList,
    setChoice,
    usersOf,
} from '@/console/areas/builder/model/choices';
import { clipOf, pasteClip } from '@/console/areas/builder/model/clipboard';
import { addWritten, removeWritten, writtenOf } from '@/console/areas/builder/model/entities';
import {
    addLanguage,
    isLanguageName,
    languagesOf,
    removeLanguage,
    renameLanguage,
    setMainLanguage,
    takeWordingTable,
    wordingTable,
} from '@/console/areas/builder/model/languages';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { addQuestion } from '@/console/areas/builder/model/questions';
import { isKept, keep, KEPT, setSetting, settingOf } from '@/console/areas/builder/model/settings';
import { idOf, placesOf, sheetOf, textOf, withValue } from '@/console/areas/builder/model/sheets';
import { startInNode } from '../../converter/node-runtime';
import { book as made, id, sheet } from './forms';

const { runtime } = await startInNode();
const samples = JSON.parse(
    runtime.run(`
import json
from samples import BROKEN, GOOD, spreadsheet
from obhijatra_converter.read import read_workbook
json.dumps([[s.name, s in GOOD, read_workbook(spreadsheet(s), s.name + ".xlsx"), list(s.files)] for s in (*GOOD, *BROKEN)])
`) as string,
) as [name: string, good: boolean, book: Workbook, files: string[]][];

/** A workbook that cannot be changed in place: a change that tries to ends the test. */
function frozen<T>(value: T): T {
    if (value && typeof value === 'object') Object.values(Object.freeze(value)).forEach(frozen);
    return value;
}
samples.forEach(([, , book]) => frozen(book));

/** What people see in the sheets: no empty cells at the end of a row, a cell with a formula as its value. */
const seen = (book: Workbook, but: SheetRole[] = []) =>
    book.sheets
        .filter((sheet) => !but.includes(sheet.role!))
        .map((sheet) => [
            sheet.name,
            sheet.columns.map((column) => textOf(column.header)),
            sheet.rows.map((row) => row.cells.map(textOf).join('\t').trimEnd()),
        ]);

/** The sheets that a change did not touch are the same objects. */
const others = (book: Workbook, but: SheetRole) => book.sheets.filter((sheet) => sheet.role !== but);

/** Every row but one is the same object, so that nothing else can have changed in it. */
function onlyRow(before: Workbook, after: Workbook, role: SheetRole, id: number) {
    const [was, is] = [sheetOf(before, role)!, sheetOf(after, role)!];
    if (was.columns.length === is.columns.length)
        was.rows.forEach((row, at) => idOf(row) === id || expect(is.rows[at]).toBe(row));
    expect(others(after, role)).toEqual(others(before, role));
}

/** Whether the columns are there that a new row needs. Where they are missing they come, and stay. */
const has = (book: Workbook, role: SheetRole, ...keys: string[]) => {
    const sheet = sheetOf(book, role);
    return !!sheet && keys.every((key) => placesOf(sheet, key).length);
};

const choicesOf = (book: Workbook) => [...listsOf(book).values()].flatMap((x) => x.choices);

describe.each(samples.map(([name, , book]) => [name, book] as const))('%s', (_, book) => {
    it('keeps everything else when one choice changes', () => {
        for (const choice of choicesOf(book)) {
            const worded = setChoice(book, choice.id, 'label', 'Something else', languagesOf(book)[0]!.name);
            onlyRow(book, worded, 'choices', choice.id);
            const cut = removeChoices(book, [choice.id]);
            expect(others(cut, 'choices')).toEqual(others(book, 'choices'));
            expect(choicesOf(cut).map((x) => x.id)).toEqual(
                choicesOf(book)
                    .map((x) => x.id)
                    .filter((x) => x !== choice.id),
            );
        }
    });

    it('gets every code back after another one was tried', () => {
        for (const choice of choicesOf(book)) {
            if (!choice.name) continue;
            const other = renameChoice(book, choice.id, 'zz_other');
            expect(choiceOf(other, choice.id)!.choice.name).toBe('zz_other');
            expect(seen(renameChoice(other, choice.id, choice.name))).toEqual(seen(book));
        }
    });

    it('is the same after a list was given another name and its own again, or copied and removed', () => {
        for (const list of listsOf(book).keys()) {
            const other = renameList(book, list, 'zz_other');
            expect([...listsOf(other).keys()]).toContain('zz_other');
            // A name that keeps the form from opening can go, and not come again.
            const again = isListName(list) ? book : other;
            expect(seen(renameList(other, 'zz_other', list))).toEqual(seen(again));
            const copy = copyList(book, list);
            expect(seen(removeList(copy.book, copy.list))).toEqual(seen(book));
        }
    });

    it('is the same after a choice was added or moved and that taken back', () => {
        if (!has(book, 'choices', 'list_name', 'name')) return;
        for (const { name, choices } of listsOf(book).values()) {
            const more = addChoice(book, name);
            expect(seen(removeChoices(more.book, [more.id]))).toEqual(seen(book));
            const [first, second] = choices;
            if (!second) continue;
            const moved = moveChoice(book, first!.id, choices[2]?.id ?? null);
            expect(listsOf(moved).get(name)!.choices[0]!.id).toBe(second.id);
            expect(others(moved, 'choices')).toEqual(others(book, 'choices'));
            expect(
                listsOf(moveChoice(moved, first!.id, second.id))
                    .get(name)!
                    .choices.map((x) => x.id),
            ).toEqual(choices.map((x) => x.id));
        }
        const made = newList(book, 'zz_list');
        expect(seen(removeList(made.book, made.list))).toEqual(seen(book));
    });

    it('is the same after a language came and went, or had another name', () => {
        if (!sheetOf(book, 'survey')) return;
        // The first one that is added is the name of the wording that is there.
        const [first] = languagesOf(book);
        const main = first!.name ?? 'Hindi (hi)';
        const named = setMainLanguage(first!.name === null ? addLanguage(book, main) : book, main);
        const next = addLanguage(named, 'Nepali (ne)');
        expect(languagesOf(next).map((x) => x.name)).toContain('Nepali (ne)');
        expect(seen(removeLanguage(next, 'Nepali (ne)'))).toEqual(seen(named));
        for (const { name } of languagesOf(book)) {
            if (name === null || !isLanguageName(name)) continue;
            const other = renameLanguage(book, name, 'Nepali (ne)');
            expect(seen(renameLanguage(other, 'Nepali (ne)', name))).toEqual(seen(book));
        }
    });

    it('stays as it is when its own table of wording is taken back', () => {
        const names = languagesOf(book).map((x) => x.name);
        const taken = takeWordingTable(book, wordingTable(book, names));
        expect(taken === null || taken.book === book).toBe(true);
    });

    it('is the same after a setting was changed and put back, or something is kept and no longer', () => {
        const title = settingOf(book, 'form_title');
        const other = setSetting(book, 'form_title', 'Something else');
        expect(others(other, 'settings')).toEqual(others(book, 'settings'));
        if (title) expect(seen(setSetting(other, 'form_title', title))).toEqual(seen(book));
        if (!has(book, 'survey', 'type', 'name')) return;
        for (const type of KEPT) {
            if (isKept(book, type)) continue;
            expect(seen(keep(keep(book, type, true), type, false))).toEqual(seen(book));
        }
    });

    it('is the same after it wrote into one more shared list and no longer', () => {
        if (!sheetOf(book, 'survey') || writtenOf(book).length) return;
        const { book: next, id } = addWritten(book, 'zz_list');
        expect(others(next, 'entities')).toEqual(book.sheets.filter((x) => x.role !== 'entities'));
        expect(writtenOf(removeWritten(next, id))).toEqual([]);
    });
});

describe('the form that the converter makes', () => {
    const convert = (book: Workbook, name: string, files: string[]) =>
        runtime.convertModel(book, { fileName: `${name}.xlsx`, files, today: '2026-12-26' });

    it('has only the languages that somebody has added, each with the pictures', () => {
        const form = made(
            sheet('survey', 'type | name | label | image', [
                ['select_one bird', 'which', 'Which bird?', 'which.png'],
            ]),
            sheet('choices', 'list_name | name | label | image', [
                ['bird', 'doyel', 'Magpie robin', 'doyel.png'],
            ]),
        );
        const next = addLanguage(addLanguage(form, 'English (en)'), 'Bangla (bn)');
        const { xform, languages } = convert(next, 'birds', ['which.png', 'doyel.png']);
        expect(languages).toEqual([
            { name: 'English (en)', code: 'en', default: true },
            { name: 'Bangla (bn)', code: 'bn', default: false },
        ]);
        for (const file of ['which.png', 'doyel.png'])
            expect(xform!.split(`jr://images/${file}`)).toHaveLength(3);
    });

    it('is still made of the only sheet after a second one came, whatever its name is', () => {
        const survey = sheet('survey', 'type | name | label', [['text', 'a', 'A']]);
        const form = made({ ...survey, name: 'Sheet1' });
        expect(convert(form, 'one', []).ok).toBe(true);
        const asked = addQuestion(form, 'select_one', { parent: null, before: null }, { label: 'B' }).book;
        for (const next of [asked, setSetting(form, 'form_title', 'One')])
            expect(convert(next, 'one', []).problems.map((x) => x.code)).not.toContain(
                'survey_sheet_missing',
            );
    });

    it('takes what was copied out of a form of KoboToolbox', () => {
        const sample = (name: string) => samples.find((x) => x[0] === name)![2];
        const plain = made(sheet('survey', 'type | name | label', [['text', 'first', 'First']]));
        const pasted = (from: Workbook, name: string) =>
            pasteClip(plain, clipOf(from, [id(from, name)]), { parent: null, before: null }).book;
        expect(convert(pasted(sample('kobo_export'), 'what'), 'one', []).problems).toEqual([]);

        // A question inside a matrix with a list of its own.
        const kobo = sample('kobo_matrix');
        const row = sheetOf(kobo, 'survey')!.rows.findIndex((x) => textOf(x.cells[1]!) === 'sold');
        const asks = withValue(kobo, 'survey', row, 'type', 'select_one yes_no');
        const matrix = addChoice(asks, 'yes_no', { label: 'Yes', language: 'English (en)' }).book;
        expect(convert(renameList(matrix, 'yes_no', 'answer'), 'matrix', []).problems).toEqual([]);
        expect(convert(pasted(matrix, 'stock'), 'one', []).problems).toEqual([]);
    });

    it('finds the list again that a formula asks for after it got another name', () => {
        const form = made(
            sheet('survey', 'type | name | label | calculation', [
                ['select_one in', 'q', 'Q'],
                ['calculate', 'n', null, "count(instance('in')/root/item)"],
            ]),
            sheet('choices', 'list_name | name | label', [['in', 'a', 'A']]),
        );
        const { problems, xform } = convert(renameList(form, 'in', 'crops'), 'one', []);
        expect(problems).toEqual([]);
        expect(xform).toContain("count(instance('crops')/root/item)");
    });

    it.each(samples.filter(([, good, book]) => good && listsOf(book).size))(
        '%s has only other codes and names of lists after all were changed',
        (name, _, book, files) => {
            const before = convert(book, name, files);
            let next = book;
            for (const { id, name: code } of choicesOf(book))
                // The marks of a scale have to be numbers.
                if (!/^\d+$/.test(code)) next = renameChoice(next, id, `${code}_zz`);
            for (const list of listsOf(book).keys()) next = renameList(next, list, `${list}_zz`);
            const after = convert(next, name, files);
            expect(after.problems).toEqual(before.problems);
            expect(after.xform!.replaceAll('_zz', '')).toBe(before.xform);
        },
    );

    it.each(samples.filter(([, good]) => good))(
        '%s is made as before with one more language, more choices and kept fields',
        (name, _, book, files) => {
            let next = addLanguage(book, 'Nepali (ne)');
            for (const list of listsOf(book).keys()) {
                // A scale without marks has a wording for its two ends only.
                if (usersOf(book, list).some((id) => outlineOf(book).byId.get(id)!.type === 'range'))
                    continue;
                next = addChoice(next, list, { label: 'zz new' }).book;
            }
            for (const type of KEPT) next = keep(next, type, true);
            const after = convert(next, name, files);
            expect(after.problems.filter((x) => x.severity === 'error')).toEqual([]);
            expect(after.ok).toBe(true);
        },
    );
});
