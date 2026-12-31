// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, h, nextTick } from 'vue';
import { afterEach, beforeAll, expect, it } from 'vitest';
import ChoiceList from '@/console/areas/builder/choices/ChoiceList.vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import { builderWords } from '@/console/areas/builder/words';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { book, sheet, table } from './forms';

beforeAll(() => startStrings([common, errors, builderWords as never]));
let close = () => {};
afterEach(() => close());

it('says beside the choice why a piece of a spreadsheet is not taken, until something changes', async () => {
    const form = book(
        sheet('survey', 'type | name', [['select_one crops', 'crop']]),
        sheet('choices', 'list_name | name | label', [
            ['crops', 'rice', 'Rice'],
            ['crops', 'jute', 'Jute'],
        ]),
    );
    const editor = createEditor(form);
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp({ render: () => h(ChoiceList, { list: 'crops', table: true }) });
    app.provide(editorKey, editor);
    app.provide(sessionKey, {
        problems: [],
        files: [],
        published: { codes: new Map([['crop', new Set(['rice'])]]) },
    } as unknown as Session);
    app.mount(root);
    close = () => (app.unmount(), root.remove());

    const paste = async (text: string) => {
        const clipboardData = new DataTransfer();
        clipboardData.setData('text/plain', text);
        const event = new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData });
        root.querySelector('[data-cell="name"]')!.dispatchEvent(event);
        await nextTick();
    };
    const said = () => root.querySelector('.choice-problem')?.textContent;
    await paste('wheat\tWheat\njute\tJute');
    expect(said()).toContain('Records have the code “rice” already');
    expect(root.querySelector('[data-cell="name"]')!.getAttribute('aria-describedby')).toBeTruthy();
    await paste('rice\tRice\ntea leaf\tTea');
    expect(said()).toContain('Line 2 has the code “tea leaf”');
    expect(editor.book).toBe(form);

    await paste('jute\tJute\nrice\tRice\ntea\tTea');
    expect(said()).toBeUndefined();
    expect(table(editor.book, 'choices').slice(1)).toEqual([
        'crops | jute | Jute',
        'crops | rice | Rice',
        'crops | tea | Tea',
    ]);
});
