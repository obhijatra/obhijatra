// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, h, reactive, shallowReactive } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';
import { afterEach, beforeAll, beforeEach, expect, test, vi } from 'vitest';
import BuilderView from '@/console/areas/builder/BuilderView.vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { sessionKey } from '@/console/areas/builder/session';
import { builderWords } from '@/console/areas/builder/words';
import { formKey } from '@/console/areas/forms/form';
import { converted, f } from '@/console/areas/forms/words';
import { projectKey } from '@/console/project';
import { ConverterLoadError } from '@/converter/converter';
import { t } from '@/fill/wording';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { closeSnack, snack } from '@/ui/snackbar';
import { book, sheet } from './forms';

beforeAll(() => startStrings([common, converted, errors, f, t, builderWords as never]));

let close = () => {};
beforeEach(() => closeSnack());
afterEach(() => close());

/** The whole page with a form that asks nothing yet. */
async function show(session: object) {
    const Page = { render: () => h(BuilderView, { name: 'Wells', above: [], draft: '/draft' }) };
    const router = createRouter({
        history: createMemoryHistory(),
        routes: [
            { path: '/build', component: Page },
            { path: '/:where', component: { render: () => h('p') } },
        ],
    });
    await router.push('/build');
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp(RouterView);
    app.use(router);
    app.provide(formKey, {} as never);
    app.provide(projectKey, {} as never);
    app.provide(editorKey, createEditor(book(sheet('survey', 'type | name | label', []))));
    app.provide(
        sessionKey,
        reactive({
            deciding: false,
            saving: 'saved',
            problems: [],
            lost: [],
            files: shallowReactive([]),
            ...session,
        }) as never,
    );
    app.mount(root);
    close = () => (app.unmount(), root.remove());
    const press = (label: string) =>
        [...document.querySelectorAll<HTMLElement>('button, [role=menuitem]')]
            .find((x) => (x.getAttribute('aria-label') ?? x.textContent).trim() === label)!
            .click();
    return { router, press };
}

test('Publishing leads to the draft, but nobody away from other work that they have gone to meanwhile', async () => {
    let saved: (all: boolean) => void;
    const { router, press } = await show({ save: () => new Promise<boolean>((done) => (saved = done)) });
    const at = () => router.currentRoute.value.path;
    press('Publish…');
    saved!(true);
    await vi.waitFor(() => expect(at()).toBe('/draft'));

    await router.push('/build');
    press('Publish…');
    await router.push('/overview');
    saved!(true);
    await new Promise((r) => setTimeout(r));
    expect(at()).toBe('/overview');
});

test('A download that does not work says so, from the menu too', async () => {
    const { press } = await show({
        spreadsheet: () => Promise.reject(new ConverterLoadError('network', '')),
    });
    press(common('more_options'));
    await vi.waitFor(() => press('Download as Excel'));
    await vi.waitFor(() => expect(snack.value?.text).toBe(converted('load_network')));
});
