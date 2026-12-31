// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeAll, expect, test } from 'vitest';
import { createApp, h, nextTick, reactive } from 'vue';
import ListSource from '@/console/areas/builder/choices/ListSource.vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { writtenOf } from '@/console/areas/builder/model/entities';
import { removeRows, withValue } from '@/console/areas/builder/model/sheets';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import WrittenList from '@/console/areas/builder/settings/WrittenList.vue';
import { builderWords } from '@/console/areas/builder/words';
import { merged } from '@/console/areas/forms/files';
import type { Attached } from '@/console/areas/forms/save';
import type { Workbook } from '@/converter/types';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { book, sheet } from './forms';

// Two questions with choices from tables: what is chosen for one never changes the choices of the other.

beforeAll(() => startStrings([common, errors, builderWords as never]));
let close = () => {};
afterEach(() => close());

const two = book(
    sheet('survey', 'type | name | label', [
        ['select_one yn', 'one', 'Which village?'],
        ['select_one yn', 'two', 'Which pump?'],
    ]),
    sheet('choices', 'list_name | name | label', [['yn', 'yes', 'Yes']]),
);
const typeOf = (form: Workbook, row: number) => form.sheets[0]!.rows[row]!.cells[0];

function begin(form = two) {
    const editor = createEditor(form);
    const had = new Map<string, string>();
    const session = reactive({
        files: [] as Attached[],
        had,
        lists: [{ id: 'l1', name: 'villages', title: '' }],
        problems: [],
        contentOf: async () => null,
        put(files: Attached[]) {
            session.files = merged(session.files, files);
            for (const { name, list = '' } of files) had.set(name, list);
        },
        addFiles: (files: File[]) => session.put(files.map((file) => ({ name: file.name, file }))),
        useList: (name: string, list: string) => session.put([{ name, list }]),
    });
    const root = document.body.appendChild(document.createElement('div'));
    /** Opens the choice of sources for a question, and does something there. */
    async function choose(name: string, what: File | string) {
        const { id } = editor.outline.byName.get(name)![0]!;
        const app = createApp({ render: () => h(ListSource, { id, open: true }) });
        app.provide(editorKey, editor).provide(sessionKey, session as unknown as Session);
        app.mount(root);
        await nextTick();
        const rows = [...document.querySelectorAll('li')];
        const lines = rows.map((x) => x.textContent!);
        if (typeof what === 'string') {
            rows.find((x) => x.textContent!.includes(what))!
                .querySelector('button')!
                .click();
        } else {
            const input = document.querySelector<HTMLInputElement>('input[type=file]')!;
            Object.defineProperty(input, 'files', { value: [what], configurable: true });
            input.dispatchEvent(new Event('change', { bubbles: true }));
        }
        await nextTick();
        app.unmount();
        return lines;
    }
    close = () => root.remove();
    return { editor, session, choose };
}
/** What the form does with a shared list, as it stands under the settings. */
async function filling(
    files: Attached[],
    had: readonly Attached[] = files,
    first = 'select_one yn',
    list = 'villages',
) {
    const editor = createEditor(
        book(
            withValue(two, 'survey', 0, 'type', first).sheets[0]!,
            sheet('entities', 'list_name | label', [[list, '${one}']]),
        ),
    );
    const session = {
        files,
        had: new Map(had.map(({ name, list = '' }) => [name, list])),
        lists: [{ id: 'l1', name: 'villages', title: '' }],
        problems: [],
        useList() {},
    };
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp({ render: () => h(WrittenList, { written: writtenOf(editor.book)[0]! }) });
    app.provide(editorKey, editor).provide(sessionKey, session as unknown as Session);
    app.mount(root);
    await nextTick();
    close = () => (app.unmount(), root.remove());
    return { root, editor, radios: [...root.querySelectorAll<HTMLInputElement>('input[type=radio]')] };
}
const table = (name: string, text = 'name,label\n1,Uttar Char') => new File([text], name);

test('A table gets no name for which another question asks, also when that one is lost or was undone', async () => {
    const { editor, session, choose } = begin();
    await choose('one', table('data.csv'));
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file data.csv');
    // It could not be saved.
    session.files = [];
    await choose('two', table('data.csv', 'name,label\n1,Pump at the school'));
    expect(typeOf(editor.book, 1)).toBe('select_one_from_file data_2.csv');
    // The question that asks for it gets it by that name.
    await choose('one', table('data.csv', 'name,label\n2,Majhipara'));
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file data.csv');
    editor.change((form) => withValue(form, 'survey', 0, 'type', 'text'));
    session.files = [];
    await choose('two', table('data.csv', 'name,label\n3,Pump at the market'));
    expect(typeOf(editor.book, 1)).toBe('select_one_from_file data_2.csv');
});

test('A name for which a form asks before it had the table counts as well', async () => {
    const asks = withValue(two, 'survey', 0, 'type', 'select_one_from_file data.csv');
    const { editor, choose } = begin(asks);
    await choose('two', table('data.csv'));
    expect(typeOf(editor.book, 1)).toBe('select_one_from_file data_2.csv');
    await choose('one', table('data.csv'));
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file data.csv');
});

test('A name for which a form asked some steps before counts as well: undoing brings the question back', async () => {
    const asks = withValue(two, 'survey', 0, 'type', 'select_one_from_file data.csv');
    const { editor, session, choose } = begin(asks);
    editor.change((form) => withValue(form, 'survey', 0, 'type', 'text'));
    await choose('two', table('data.csv'));
    expect(typeOf(editor.book, 1)).toBe('select_one_from_file data_2.csv');
    editor.undo();
    editor.undo();
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file data.csv');
    expect(session.files.map((x) => x.name)).toEqual(['data_2.csv']);
    // And the other way round: a step that can be done once more.
    const { editor: other, choose: choosing } = begin();
    other.change((form) => withValue(form, 'survey', 0, 'type', 'select_one_from_file villages.csv'));
    other.undo();
    expect((await choosing('two', 'villages')).join()).toContain('villages_2.csv');
});

test("A shared list leaves another question's own table of the same name alone", async () => {
    const { editor, session, choose } = begin();
    await choose('one', table('villages.csv'));
    const own = session.files[0];
    expect(await choose('two', 'villages')).toContain('villagesvillages_2.csv');
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file villages.csv');
    expect(typeOf(editor.book, 1)).toBe('select_one_from_file villages_2.csv');
    expect(session.files).toEqual([own, { name: 'villages_2.csv', list: 'l1' }]);
    // The next question takes the same rows, and does not bring the list along once more.
    const lines = await choose('one', 'villages_2.csv');
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file villages_2.csv');
    expect(session.files).toHaveLength(2);
    expect(lines.filter((x) => x.includes('In use'))).toEqual([expect.stringContaining('villages.csv')]);
});

test('A shared list has its own name when that is free, also once more after undoing', async () => {
    const { editor, session, choose } = begin();
    await choose('one', 'villages');
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file villages.csv');
    expect((await choose('one', 'villages')).join()).toContain('In use');
    editor.undo();
    session.files = [];
    await choose('two', 'villages');
    expect(typeOf(editor.book, 1)).toBe('select_one_from_file villages.csv');
});

test("Rows of a shared list are not chosen from the form's own table of that name", async () => {
    const own = await filling([{ name: 'villages.csv', file: table('villages.csv') }]);
    expect(own.radios.map((x) => x.disabled)).toEqual([false, true, true]);
    expect(own.root.textContent).toContain('a table of its own called “villages.csv”');
    close();
    // Nor under the name of one that could not be saved, or that the form is still waiting for.
    const waits = 'select_multiple_from_file villages.csv';
    const missing: [Attached[], string][] = [
        [[{ name: 'villages.csv' }], waits],
        [[{ name: 'villages.csv' }], 'select_one_from_file villages.csv'],
        [[], waits],
    ];
    for (const [had, type] of missing) {
        expect((await filling([], had, type)).radios.map((x) => x.disabled)).toEqual([false, true, true]);
        close();
    }
    // A question that asks for exactly these rows has them already.
    const asks = await filling([], [], 'select_one_from_file villages.csv');
    expect(asks.radios.map((x) => x.disabled)).toEqual([false, false, false]);
    close();
    for (const files of [[], [{ name: 'villages.csv', list: 'l1' }]]) {
        const { root, radios, editor } = await filling(files);
        expect(radios.map((x) => x.disabled)).toEqual([false, false, false]);
        expect(root.textContent).not.toContain('a table of its own');
        radios[1]!.click();
        await nextTick();
        expect(typeOf(editor.book, 0)).toBe('select_one_from_file villages.csv');
        close();
    }
});

test('Rows can be chosen again after the question for them was undone, deleted or changed', async () => {
    // A list that is not on the server yet: the form names its file, and nothing comes.
    const { root, editor, radios } = await filling([], [], 'select_one yn', 'pumps');
    const isOpen = async () => {
        await nextTick();
        expect(root.textContent).not.toContain('a table of its own');
        expect(radios.map((x) => x.disabled)).toEqual([false, false, false]);
    };
    radios[1]!.click();
    await isOpen();
    expect(typeOf(editor.book, 0)).toBe('select_one_from_file pumps.csv');
    editor.undo();
    expect(typeOf(editor.book, 0)).toBe('select_one yn');
    await isOpen();
    editor.redo();
    // A formula that looks something up in these rows stays when nobody chooses one any more.
    editor.change((form) =>
        withValue(form, 'survey', 1, 'relevant', "count(instance('pumps')/root/item) > 0"),
    );
    radios[0]!.click();
    editor.change((form) => removeRows(form, 'survey', 0));
    await isOpen();
    close();
    // A form can come with such a question and without a table.
    const came = await filling([], [], 'select_one_from_file villages.csv');
    came.editor.change((form) => withValue(form, 'survey', 0, 'type', 'text'));
    await nextTick();
    expect(came.radios.map((x) => x.disabled)).toEqual([false, false, false]);
    close();
    // Whoever has asked for a table of that name before still waits for that one.
    const waits = await filling([], [], 'select_multiple_from_file villages.csv');
    waits.editor.change((form) => withValue(form, 'survey', 0, 'type', 'select_one_from_file villages.csv'));
    waits.editor.change((form) => withValue(form, 'survey', 0, 'type', 'text'));
    await nextTick();
    expect(waits.radios.map((x) => x.disabled)).toEqual([false, true, true]);
});
