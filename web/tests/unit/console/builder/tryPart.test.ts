// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, nextTick, reactive } from 'vue';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import type { Workbook } from '@/converter/types';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import TryPart from '@/console/areas/builder/TryPart.vue';
import { builderWords } from '@/console/areas/builder/words';
import { projectKey } from '@/console/project';
import { common, startStrings } from '@/lib/i18n';
import { book, sheet } from './forms';

// The form itself is tried out in the browser tests.
vi.mock('@/console/areas/forms/TryForm.vue', () => ({ default: { render: () => 'The form' } }));
beforeAll(() => startStrings([common, builderWords as never]));

let close = () => {};
afterEach(() => close());

/** What the page says, for a form of which the converter has seen `xform` last without mistakes. */
async function show(form: Workbook, xform: string | null, more: Partial<Session> = {}) {
    const session = reactive({
        problems: [],
        files: [],
        lists: [],
        checking: false,
        unchecked: '',
        xform,
        ...more,
    });
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp(TryPart);
    app.provide(editorKey, createEditor(form));
    app.provide(sessionKey, session as unknown as Session);
    app.provide(projectKey, { can: () => true } as never);
    app.mount(root);
    await nextTick();
    close = () => {
        close = () => {};
        app.unmount();
        root.remove();
    };
    return { session, text: () => root.textContent!.replace(/\s+/g, ' ') };
}

const EMPTY = '<h:html><h:body/></h:html>';
const ASKING = '<h:html><h:body><input ref="/data/a"/></h:body></h:html>';
const survey = (...types: string[]) =>
    book(
        sheet(
            'survey',
            'type | name | label',
            types.map((type, i) => [type, `q${i}`, 'Which village?']),
        ),
    );
const mistake: Partial<Session> = {
    problems: [{ problem: { code: 'choice_file_not_named', severity: 'error', args: {} }, spot: {} }],
};

it('says that a form has no question yet only when it has none', async () => {
    const none = await show(survey(), EMPTY);
    expect(none.text()).toContain('Add the first question');
    close();
    const hidden = await show(survey('calculate'), EMPTY);
    expect(hidden.text()).toContain('Add the first question');
    close();

    // The last form without mistakes is the one before the first question.
    const first = await show(survey('select_one_from_file'), EMPTY, mistake);
    expect(first.text()).not.toContain('Add the first question');
    expect(first.text()).toContain('It has mistakes. Correct them first.');
    Object.assign(first.session, { checking: true });
    await nextTick();
    Object.assign(first.session, { checking: false, problems: [], xform: ASKING });
    await nextTick();
    expect(first.text()).toContain('The form');
    expect(first.text()).not.toContain('It has mistakes');
});
