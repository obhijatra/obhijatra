// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, h, nextTick, ref } from 'vue';
import { afterEach, beforeAll, expect, it } from 'vitest';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import WordingField from '@/console/areas/builder/question/WordingField.vue';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import { builderWords } from '@/console/areas/builder/words';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { book, sheet, table } from './forms';

beforeAll(() => startStrings([common, errors, builderWords as never]));
let close = () => {};
afterEach(() => close());

function show(label: string, bangla?: string) {
    const editor = createEditor(
        bangla === undefined
            ? book(sheet('survey', 'type | name | label', [['text', 'q', label]]))
            : book(
                  sheet('survey', 'type | name | label::English (en) | label::Bangla (bn)', [
                      ['text', 'q', label, bangla],
                  ]),
              ),
    );
    const root = document.body.appendChild(document.createElement('div'));
    const field = ref<{ insert(text: string): Promise<void> }>();
    const item = () => editor.outline.byName.get('q')![0]!;
    const app = createApp({
        render: () => h(WordingField, { ref: field, item: item(), column: 'label', label: 'Question' }),
    });
    app.provide(editorKey, editor);
    app.provide(sessionKey, {
        problems: [],
        files: [],
        published: { names: new Set() },
    } as unknown as Session);
    app.mount(root);
    close = () => (app.unmount(), root.remove());
    const area = root.querySelector('textarea')!;
    return { editor, area, insert: (text: string) => field.value!.insert(text) };
}

it.each([
    ['How old is', 'How old is ${name}'],
    ['How old is ', 'How old is ${name}'],
    ['Hello,', 'Hello, ${name}'],
    ['আপনার নাম কি', 'আপনার নাম কি ${name}'],
    ['${first}', '${first} ${name}'],
    ['Old (', 'Old (${name}'],
    ['', '${name}'],
])('An answer that is put into %j stands by itself', async (before, after) => {
    const { area, insert } = show(before);
    // Nobody has been in the field, so it goes to the end.
    await insert('${name}');
    // A space at the end shows as long as somebody is in the field.
    expect(area.value).toBe(after);
});

it('It goes where the caret stood', async () => {
    const { area, insert } = show('Is still there?');
    area.focus();
    area.setSelectionRange(2, 2);
    area.blur();
    await insert('${name}');
    expect(area.value).toBe('Is ${name} still there?');
    expect(area.selectionStart).toBe('Is ${name}'.length);
    // Also on a new line that is still empty.
    area.value = 'Is\n';
    area.dispatchEvent(new Event('input', { bubbles: true }));
    area.setSelectionRange(3, 3);
    area.blur();
    await insert('${name}');
    expect(area.value).toBe('Is\n${name}');
});

it('It goes into the language on screen, and the other one stays as it is', async () => {
    const { editor, insert } = show('How old is', 'আপনার নাম কী');
    editor.language = 'Bangla (bn)';
    await nextTick();
    const inBangla = document.querySelector('textarea')!;
    expect(inBangla.value).toBe('আপনার নাম কী');
    inBangla.focus();
    inBangla.setSelectionRange(3, 3);
    inBangla.blur();
    editor.language = 'English (en)';
    await nextTick();
    await insert('${name}');
    expect(table(editor.book)[1]).toBe('text | q | How old is ${name} | আপনার নাম কী');
    expect(editor.language).toBe('English (en)');
    expect(document.querySelector('textarea')!.value).toBe('How old is ${name}');
});
