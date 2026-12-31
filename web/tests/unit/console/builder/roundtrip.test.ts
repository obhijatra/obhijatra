// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Every sample of the converter, also those with mistakes in them, is read as a workbook, changed in one place and put
// back. The converter runs in Node as in the browser, see tests/unit/converter/node-runtime.ts.

import { describe, expect, it } from 'vitest';
import type { Cell, SheetRow, Workbook } from '@/converter/types';
import { checkForm } from '@/console/areas/builder/checks';
import { createEditor } from '@/console/areas/builder/editor';
import { clipFromText, clipOf, clipText, pasteClip } from '@/console/areas/builder/model/clipboard';
import { renameItem, takenNames, usesOf } from '@/console/areas/builder/model/names';
import { type Item, outlineOf } from '@/console/areas/builder/model/outline';
import {
    addQuestion,
    canMove,
    canWrap,
    changeType,
    duplicateItems,
    moveItems,
    removeItems,
    setValue,
    setWording,
    unwrap,
    wrapItems,
} from '@/console/areas/builder/model/questions';
import { columnsOf, idOf, placesOf, sheetOf, textOf } from '@/console/areas/builder/model/sheets';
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
const all = samples.map(([name, , book]) => [name, frozen(book)] as const);

/** A workbook that cannot be changed in place: a change that tries to ends the test. */
function frozen<T>(value: T): T {
    if (value && typeof value === 'object') Object.values(Object.freeze(value)).forEach(frozen);
    return value;
}

const end = { parent: null, before: null };
const place = (book: Workbook, item: Item) => {
    const beside = item.parent?.children ?? outlineOf(book).items;
    return { parent: item.parent?.id ?? null, before: beside[beside.indexOf(item) + 1]?.id ?? null };
};

/** A cell without its formula, whose places follow the rows that move. */
const withoutFormula = (cell: Cell): Cell => {
    if (!cell || typeof cell === 'string' || !cell.f) return cell;
    const { f: _, ...rest } = cell;
    return rest;
};
const content = (row: SheetRow) => ({ ...row, cells: row.cells.map(withoutFormula) });

/**
 * Whether everything but the rows with these numbers is what it was: the other rows of the survey in their order, cell
 * for cell, all other sheets, and the columns. New columns may have been put in, empty in the other rows.
 */
function restIsSame(before: Workbook, after: Workbook, but: readonly number[]) {
    const [was, is] = [sheetOf(before, 'survey')!, sheetOf(after, 'survey')!];
    const old = columnsOf(is).flatMap((_, i) => (was.columns.includes(is.columns[i]!) ? [i] : []));
    expect(old.map((i) => is.columns[i])).toEqual(was.columns);
    const rest = (rows: readonly SheetRow[]) => rows.filter((row) => !but.includes(idOf(row)));
    const width = was.columns.length;
    const cells = (row: SheetRow, places: readonly number[]) =>
        places.map((i) => withoutFormula(row.cells[i] ?? null));
    const everywhere = Array.from({ length: width }, (_, i) => i);
    expect(rest(is.rows).map((row) => cells(row, old))).toEqual(
        rest(was.rows).map((row) => cells(row, everywhere)),
    );
    expect(rest(is.rows).map(idOf)).toEqual(rest(was.rows).map(idOf));
    expect(after.sheets).toHaveLength(before.sheets.length);
    before.sheets.forEach((sheet, i) => {
        if (sheet === was) return;
        const now = after.sheets[i]!;
        expect({ ...now, rows: now.rows.map(content) }).toEqual({ ...sheet, rows: sheet.rows.map(content) });
    });
    expect({ ...after, sheets: [] }).toEqual({ ...before, sheets: [] });
}

const rowsOf = (book: Workbook, item: Item) =>
    sheetOf(book, 'survey')!
        .rows.slice(item.row, item.last + 1)
        .map(idOf);

describe.each(all)('%s', (_, book) => {
    const outline = outlineOf(book);
    const survey = sheetOf(book, 'survey');
    if (!survey) return it('has no questions', () => expect(outline.all).toEqual([]));
    const items = outline.all;

    it('keeps everything else when the wording, a rule or the name of one question changes', () => {
        const language = columnsOf(survey).find((column) => column?.key === 'label')?.language ?? null;
        for (const item of items) {
            const own = [idOf(survey.rows[item.row]!)];
            const label = placesOf(survey, 'label', language)[0];
            const worded = setWording(book, item.id, 'Something else', language);
            restIsSame(book, worded, own);
            // Rows that did not change are the same objects, so that nothing is drawn or worked out again for them.
            if (label !== undefined)
                sheetOf(worded, 'survey')!.rows.forEach(
                    (row, at) => at === item.row || expect(row).toBe(survey.rows[at]),
                );
            const cell = label === undefined ? undefined : survey.rows[item.row]!.cells[label];
            if (typeof cell === 'string' && cell.trim() === cell && textOf(cell) === cell)
                expect(setWording(worded, item.id, cell, language)).toEqual(book);

            const ruled = setValue(book, item.id, 'relevant', '1 = 1');
            restIsSame(book, ruled, own);
        }
    });

    it('gives every name back after another one was tried', () => {
        for (const item of items) {
            const name = survey.rows[item.row]!.cells[placesOf(survey, 'name')[0] ?? -1];
            if (!item.name || name !== item.name) continue;
            const renamed = renameItem(book, item.id, 'zz_other');
            expect(takenNames(renamed).has('zz_other')).toBe(true);
            // A cell with a formula is written as text when what it says changes.
            const again = renameItem(renamed, item.id, item.name);
            expect({
                ...again,
                sheets: again.sheets.map((s) => ({ ...s, rows: s.rows.map(plain) })),
            }).toEqual({
                ...book,
                sheets: book.sheets.map((s) => ({ ...s, rows: s.rows.map(plain) })),
            });
        }
    });

    it('is the same after something was added and removed again', () => {
        for (const type of ['text', 'select_one', 'begin_repeat', 'range']) {
            for (const at of [
                end,
                ...items.map((item) => ({ parent: item.parent?.id ?? null, before: item.id })),
            ]) {
                const { book: more, id } = addQuestion(book, type, at);
                expect(outlineOf(more).byId.has(id)).toBe(true);
                const added = rowsOf(more, outlineOf(more).byId.get(id)!);
                if (type !== 'select_one') restIsSame(book, more, added);
                const less = removeItems(more, [id]);
                // A sheet without headers keeps those that were needed, and a new list of choices stays.
                if (placesOf(survey, 'type').length) expect(sheetOf(less, 'survey')).toEqual(survey);
                if (type === 'select_one') continue;
                if (placesOf(survey, 'type').length) expect(less).toEqual(book);
                else restIsSame(book, less, []);
            }
        }
    });

    it('is the same after a question was moved away and back', () => {
        const groups = items.filter((item) => item.kind === 'group' || item.kind === 'repeat');
        for (const item of items) {
            for (const to of [
                end,
                { parent: null, before: outline.items[0]!.id },
                ...groups.map((group) => ({ parent: group.id, before: null })),
            ]) {
                if (!canMove(book, [item.id], to)) continue;
                const away = moveItems(book, [item.id], to);
                restIsSame(book, away, rowsOf(book, item));
                const back = place(book, item);
                if (!canMove(away, [item.id], back)) continue;
                const home = moveItems(away, [item.id], back);
                // Among empty rows and remarks it can come to stand on the other side of them.
                const ends = [item.row - 1, item.last + 1].map((row) => survey.rows[row]);
                if (ends.every((row) => !row || row.cells.some((_, i) => i < 3 && textOf(row.cells[i]))))
                    expect(home).toEqual(book);
                else expect(outlineOf(home).all.map(({ id }) => id)).toEqual(items.map(({ id }) => id));
            }
        }
    });

    it('is the same after a group was put around questions and taken away', () => {
        for (const item of items)
            for (const kind of ['group', 'repeat'] as const) {
                if (!canWrap(book, [item.id])) continue;
                const { book: wrapped, id } = wrapItems(book, [item.id], kind);
                expect(outlineOf(wrapped).byId.get(item.id)!.parent!.id).toBe(id);
                expect(unwrap(wrapped, id)).toEqual(book);
            }
    });

    it('is the same after copies were made, or pasted as text, and removed', () => {
        for (const item of items) {
            const { book: more, ids } = duplicateItems(book, [item.id]);
            const copied = ids.flatMap((id) => rowsOf(more, outlineOf(more).byId.get(id)!));
            const less = removeItems(more, ids);
            // A list whose choices name the question is another one for the copy.
            if (JSON.stringify(clipOf(book, [item.id]).choices).includes(`\${${item.name}}`)) {
                expect(sheetOf(less, 'survey')).toEqual(survey);
                continue;
            }
            restIsSame(book, more, copied);
            expect(less).toEqual(book);
            const text = clipFromText(clipText(clipOf(book, [item.id])));
            if (text) expect(pasteClip(book, text, end).ids.length).toBeGreaterThan(0);
        }
    });

    it('keeps everything else when a question gets another type', () => {
        for (const item of items)
            for (const type of ['text', 'select_multiple_from_file', 'note', 'begin_repeat', 'begin_group']) {
                const next = changeType(book, item.id, type);
                const own = [survey.rows[item.row]!, survey.rows[item.last]!].map(idOf);
                // With several answers the rules that ask for one of its choices are written in another way.
                const rules = type === 'select_multiple_from_file' ? usesOf(book, item.name) : [];
                restIsSame(book, next, [...own, ...rules.flatMap(({ id }) => id ?? [])]);
            }
    });

    it('is the very same workbook after undoing', () => {
        const editor = createEditor(book);
        for (const { id } of items) {
            editor.change((b) => setWording(b, id, 'x', null));
            editor.change((b) => renameItem(b, id, `n${id}`));
            editor.change((b) => changeType(b, id, 'select_one'));
            editor.change((b) => duplicateItems(b, [id]).book);
            editor.change((b) => moveItems(b, [id], end));
            editor.change((b) => removeItems(b, [id]));
            while (editor.canUndo) editor.undo();
            expect(editor.book).toBe(book);
        }
    });
});

const plain = (row: SheetRow) => ({ ...row, cells: row.cells.map(textOf) });

it('finds no mistake of its own in a form that the converter takes', () => {
    const found = samples.flatMap(([name, good, book]) =>
        good ? checkForm(book, []).map(({ code, at }) => `${name} ${at?.cell} ${code}`) : [],
    );
    expect(found).toEqual([]);
});

describe('the form that the converter makes', () => {
    const options = (name: string, files: string[]) => ({
        fileName: `${name}.xlsx`,
        files,
        today: '2026-12-26',
    });
    it.each(samples.filter(([, good]) => good))(
        '%s has only other names after all were changed',
        (name, _, book, files) => {
            const before = runtime.convertModel(book, options(name, files));
            let next = book;
            for (const item of outlineOf(book).all) {
                if (!item.name || item.type === 'audit' || item.type.endsWith('external')) continue;
                next = renameItem(next, item.id, `${item.name}_zz`);
            }
            const after = runtime.convertModel(next, options(name, files));
            expect(after.problems).toEqual([]);
            expect(after.ok).toBe(before.ok);
            expect(after.xform!.replaceAll('_zz', '')).toBe(before.xform);
        },
    );
});
