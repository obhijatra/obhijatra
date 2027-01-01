// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, h, nextTick, ref } from 'vue';
import { afterEach, beforeAll, expect, it } from 'vitest';
import ListName from '@/console/areas/builder/choices/ListName.vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { builderWords } from '@/console/areas/builder/words';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { book, sheet } from './forms';

beforeAll(() => startStrings([common, errors, builderWords as never]));
let close = () => {};
afterEach(() => close());

it('says why a list cannot have a name', async () => {
    const form = book(sheet('choices', 'list_name | name', [['crops', 'rice']]));
    const open = ref(false);
    const taken: string[] = [];
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp({
        render: () =>
            h(ListName, {
                title: 'New list',
                open: open.value,
                'onUpdate:open': (to: boolean) => (open.value = to),
                onName: (name: string) => taken.push(name),
            }),
    });
    app.provide(editorKey, createEditor(form));
    app.mount(root);
    close = () => (app.unmount(), root.remove());
    open.value = true;
    await nextTick();
    const give = async (name: string) => {
        const input = document.querySelector('input')!;
        input.value = name;
        input.dispatchEvent(new Event('input', { bubbles: true }));
        document.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
        await nextTick();
        return document.querySelector('form')!.textContent;
    };
    expect(await give(' ')).toContain('Give the list a name.');
    expect(await give('crops')).toContain('Another list has this name.');
    expect(await give("men's crops")).toContain('Leave out the apostrophe (’).');
    expect(await give('men’s')).toContain('Leave out the apostrophe (’).');
    expect(taken).toEqual([]);
    await give('mens crops');
    expect(taken).toEqual(['mens_crops']);
});
