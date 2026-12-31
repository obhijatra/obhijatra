// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, h, nextTick } from 'vue';
import { afterEach, beforeAll, expect, it } from 'vitest';
import ChoiceList from '@/console/areas/builder/choices/ChoiceList.vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import { builderWords } from '@/console/areas/builder/words';
import type { Workbook } from '@/converter/types';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { snack } from '@/ui/snackbar';
import { book, sheet, table } from './forms';

beforeAll(() => startStrings([common, errors, builderWords as never]));
let close = () => {};
afterEach(() => close());

function show(form: Workbook, asTable: boolean) {
    const editor = createEditor(form);
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp({ render: () => h(ChoiceList, { list: 'crops', table: asTable }) });
    app.provide(editorKey, editor);
    app.provide(sessionKey, {
        problems: [],
        files: [],
        published: { codes: new Map([['crop', new Set(['rice'])]]) },
    } as unknown as Session);
    app.mount(root);
    close = () => (app.unmount(), root.remove());
    return { editor, root };
}

it('says beside the choice why a piece of a spreadsheet is not taken, until something changes', async () => {
    const form = book(
        sheet('survey', 'type | name', [['select_one crops', 'crop']]),
        sheet('choices', 'list_name | name | label', [
            ['crops', 'rice', 'Rice'],
            ['crops', 'jute', 'Jute'],
        ]),
    );
    const { editor, root } = show(form, true);

    const paste = async (text: string) => {
        const clipboardData = new DataTransfer();
        clipboardData.setData('text/plain', text);
        const event = new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData });
        root.querySelector('[data-cell="name"]')!.dispatchEvent(event);
        await nextTick();
    };
    const said = () => root.querySelector('.choice-problem')?.textContent;
    await paste('wheat\tWheat\njute\tJute');
    expect(said()).toContain('The form was published with the code “rice”');
    expect(root.querySelector('[data-cell="name"]')!.getAttribute('aria-describedby')).toBeTruthy();
    await paste('rice\tRice\ntea leaf\tTea');
    expect(said()).toContain('Row 2 has the code “tea leaf”');
    expect(editor.book).toBe(form);

    await paste('jute\tJute\nrice\tRice\ntea\tTea');
    expect(said()).toBeUndefined();
    expect(table(editor.book, 'choices').slice(1)).toEqual([
        'crops | jute | Jute',
        'crops | rice | Rice',
        'crops | tea | Tea',
    ]);
});

it('says which formulas to check after a piece of a spreadsheet changed codes', async () => {
    const { root } = show(
        book(
            sheet('survey', 'type | name | label | relevant', [
                ['select_one crops', 'main', 'Main crop'],
                ['text', 'why', 'Why?', "contains(${main}, 'jut') or concat(${main}, '') = 'tea'"],
            ]),
            sheet('choices', 'list_name | name', [
                ['crops', 'jute'],
                ['crops', 'tea'],
            ]),
        ),
        true,
    );
    const clipboardData = new DataTransfer();
    clipboardData.setData('text/plain', 'fibre\ncha');
    root.querySelector('[data-cell="name"]')!.dispatchEvent(
        new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData }),
    );
    await nextTick();
    expect(snack.value!.text).toBe(
        'The codes are changed. Check these formulas, because they may now give a different result: “Why?, Show only if”',
    );
});

it('Enter makes a new choice, but never a second empty one beside another', async () => {
    const form = book(
        sheet('survey', 'type | name', [['select_one crops', 'crop']]),
        sheet('choices', 'list_name | name | label', [
            ['crops', 'rice', 'Rice'],
            ['crops', null, null],
            ['crops', 'jute', 'Jute'],
        ]),
    );
    const { editor, root } = show(form, false);
    const rows = () => [...root.querySelectorAll('[data-choice]')];
    const enter = async (at: number) => {
        const field = rows()[at]!.querySelector('textarea')!;
        field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
        await nextTick();
        await nextTick();
        await nextTick();
        return rows().findIndex((row) => row.contains(document.activeElement));
    };
    expect(await enter(0)).toBe(1);
    expect(editor.book).toBe(form);
    expect(await enter(2)).toBe(3);
    expect(rows()).toHaveLength(4);
    // One empty choice at the end is enough.
    await enter(3);
    expect(rows()).toHaveLength(4);
    expect(await enter(1)).toBe(2);
    expect(rows()).toHaveLength(4);
});
