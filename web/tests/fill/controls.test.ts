// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom
import { afterEach, beforeAll, describe, expect, it } from 'vitest';
import { type Component, defineComponent, h, provide, ref } from 'vue';
import { parseAppearance } from '@/engine/appearance';
import { FILL, type Fill } from '@/fill/context';
import NumberControl from '@/fill/controls/NumberControl.vue';
import TextControl from '@/fill/controls/TextControl.vue';
import { t } from '@/fill/wording';
import { mount } from '../ui/mount';

beforeAll(() => t.load());

let page: ReturnType<typeof mount> | undefined;
afterEach(() => page?.done());

/** Shows the control of a question without an answer, and gives the notes under its field. */
function notesOf(control: Component, type: string, appearance: string): (string | null)[] {
    const fill = {
        speech: ref({ lang: undefined, dir: 'auto' }),
        unread: new Map(),
        cleared: ref(null),
        beforeLeaving: () => () => {},
    };
    const question = {
        id: '/data/q',
        type,
        value: null,
        settings: {},
        appearance: parseAppearance(appearance),
    };
    page = mount(
        defineComponent(() => {
            provide(FILL, fill as unknown as Fill);
            return () => h(control, { question, attrs: { 'aria-labelledby': 'label' }, alone: true });
        }),
    );
    return page.all('.ui-field-note').map((note) => note.textContent.trim());
}

describe('a question that another app should answer', () => {
    it.each([
        ['text', TextControl],
        ['integer', NumberControl],
        ['decimal', NumberControl],
    ])('says so under its field: %s', (type, control) => {
        expect(notesOf(control, type, "ex:org.example.scale(unit='kg')")).toEqual([t('other_app')]);
    });

    it.each([
        ['text', TextControl],
        ['integer', NumberControl],
    ])('is no other question: %s', (type, control) => {
        expect(notesOf(control, type, '')).toEqual([]);
    });
});
