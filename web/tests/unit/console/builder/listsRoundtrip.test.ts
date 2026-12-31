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
import { addWritten, removeWritten, writtenOf } from '@/console/areas/builder/model/entities';
import {
    addLanguage,
    isLanguageName,
    languagesOf,
    removeLanguage,
    renameLanguage,
    takeWordingTable,
    wordingTable,
} from '@/console/areas/builder/model/languages';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { isKept, keep, KEPT, setSetting, settingOf } from '@/console/areas/builder/model/settings';
import { idOf, placesOf, sheetOf, textOf } from '@/console/areas/builder/model/sheets';
import { startInNode } from '../../converter/node-runtime';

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
            expect(seen(renameList(other, 'zz_other', list))).toEqual(seen(book));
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
        const named = first!.name === null ? addLanguage(book, 'Hindi (hi)') : book;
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
