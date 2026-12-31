// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeAll, describe, expect, it } from 'vitest';
import { createApp, h, nextTick, reactive } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import type { Workbook } from '@/converter/types';
import BuilderView from '@/console/areas/builder/BuilderView.vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { removeLanguage, setMainLanguage } from '@/console/areas/builder/model/languages';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import { builderWords } from '@/console/areas/builder/words';
import { formKey } from '@/console/areas/forms/form';
import { f } from '@/console/areas/forms/words';
import { projectKey } from '@/console/project';
import { t } from '@/fill/wording';
import { common, startStrings } from '@/lib/i18n';
import PageOverlays from '@/ui/PageOverlays.vue';
import { closeSnack, showSnack, snack } from '@/ui/snackbar';
import { book, id, sheet, table } from './forms';

// The page of the builder as a whole: which keys belong to the page and which to the field they are pressed in, and
// what is on screen.

beforeAll(() => startStrings([common, f, t, builderWords as never]));

let close = () => {};
afterEach(() => (close(), closeSnack()));

const settle = async () => {
    for (let i = 0; i < 6; i++) await nextTick();
};
const wells = (): Workbook =>
    book(
        sheet('survey', 'type | name | label', [
            ['text', 'owner', 'Who owns the well?'],
            ['integer', 'depth', 'How deep is it?'],
            ['integer', 'users', 'How many use it?'],
            ['select_one yn', 'state', 'Does it give water?'],
        ]),
        sheet('choices', 'list_name | name | label', [
            ['yn', 'yes', 'Yes'],
            ['yn', 'no', 'No'],
        ]),
    );

async function show(open = '', { form = wells(), width = 1280, part = '' } = {}) {
    (globalThis as unknown as { happyDOM: { setViewport(to: object): void } }).happyDOM.setViewport({
        width,
    });
    const editor = createEditor(form);
    const session = reactive({
        saving: 'saved',
        savedAt: 1,
        refusal: '',
        theirs: null,
        deciding: false,
        problems: [],
        unchecked: '',
        checking: false,
        files: [],
        lost: [],
        had: new Set(),
        heard() {},
        lists: [],
        published: { names: new Set(), codes: new Map(), versions: [], formId: '' },
        save: async () => true,
        addressOf: async () => null,
    });
    const router = createRouter({
        history: createMemoryHistory(),
        routes: [{ path: '/:all(.*)', component: { render: () => null } }],
    });
    const place = editor.outline.all.findIndex((item) => item.name === open) + 1;
    await router.push({
        path: '/build',
        query: { ...(part && { part }), ...(place && { q: String(place) }) },
    });
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp({
        render: () => [h(BuilderView, { name: 'Wells', above: [], draft: '/draft' }), h(PageOverlays)],
    });
    app.use(router);
    app.provide(editorKey, editor);
    app.provide(sessionKey, session as unknown as Session);
    app.provide(formKey, {} as never);
    app.provide(projectKey, {} as never);
    app.mount(root);
    await settle();
    close = () => {
        close = () => {};
        app.unmount();
        root.remove();
    };
    const named = (el: HTMLElement) =>
        (el.getAttribute('aria-label') ?? '') ||
        [...((el as HTMLInputElement).labels ?? [])].map((label) => label.textContent).join(' ') ||
        el.textContent;
    const page = {
        root,
        editor,
        session,
        rows: () => table(editor.book),
        line: (name: string) => root.querySelector<HTMLElement>(`[data-item="${id(editor.book, name)}"]`)!,
        /** The question on which the keyboard is, in the outline. */
        at: () =>
            editor.outline.byId.get(
                Number(document.activeElement?.closest<HTMLElement>('[data-item]')?.dataset['item']),
            )?.name,
        find<E extends HTMLElement = HTMLInputElement>(name: string): E {
            const all = [...root.querySelectorAll<E>('input, textarea, select, button')];
            const found = all.find((el) => named(el)!.trim() === name);
            if (!found) throw new Error(`Nothing is called "${name}": ${all.map(named).join(' | ')}`);
            return found;
        },
        async type(field: HTMLInputElement | HTMLTextAreaElement, text: string) {
            field.focus();
            field.value = text;
            field.dispatchEvent(new Event('input', { bubbles: true }));
            await settle();
        },
        async open(setting: string) {
            const all = [...root.querySelectorAll<HTMLElement>('.q-setting-button[aria-expanded="false"]')];
            all.find((el) => el.textContent!.trim().startsWith(setting))?.click();
            await settle();
        },
        /** Presses keys where the keyboard is. Gives back whether the browser does what it does with the last one. */
        async press(...keys: (string | KeyboardEventInit)[]): Promise<boolean> {
            let own = true;
            for (const key of keys) {
                const init = typeof key === 'string' ? { key } : key;
                const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
                own = document.activeElement!.dispatchEvent(event);
                await settle();
            }
            return own;
        },
    };
    return page;
}
const undo = { key: 'z', ctrlKey: true };

describe('Undoing with the keys', () => {
    /** Something is changed in the first question, and another one is open. */
    async function changed(open: string) {
        const page = await show('owner');
        await page.type(page.find('Wording of the question'), 'Whose well is it?');
        page.editor.open = id(page.editor.book, open);
        await settle();
        return page;
    }

    it('leaves the letters of a name to the browser until the form has them', async () => {
        const page = await changed('depth');
        const { book: before } = page.editor;
        await page.type(page.find('Name in the data'), 'depth_feet');
        expect(await page.press(undo)).toBe(true);
        expect(page.editor.book).toBe(before);
        expect(page.editor.item?.name).toBe('depth');
        // Taken over, it is a change of the form like any other.
        await page.press('Enter');
        expect(page.editor.item?.name).toBe('depth_feet');
        expect(await page.press(undo)).toBe(false);
        expect(page.editor.book).toBe(before);
    });

    it('does the same in the code of a choice', async () => {
        const page = await changed('state');
        const { book: before } = page.editor;
        page.root.querySelector<HTMLElement>('.choice-more')!.click();
        await settle();
        await page.type(page.find('Code'), 'yes_all_year');
        expect(await page.press(undo)).toBe(true);
        expect(page.editor.book).toBe(before);
    });

    it('does the same while somebody looks for a question or writes a word for the look', async () => {
        const page = await changed('depth');
        const { book: before } = page.editor;
        await page.open('Show only if');
        page.find('Add a condition').click();
        await settle();
        await page.type(page.find('Question'), 'own');
        expect(await page.press(undo)).toBe(true);
        await page.press('Escape');
        expect(await page.press(undo)).toBe(false);
        page.editor.redo();
        await page.open('Look');
        page.find('Write another word').click();
        await settle();
        await page.type(page.find('Other words for the look'), 'w4');
        expect(await page.press(undo)).toBe(true);
        expect(page.editor.book).toBe(before);
    });

    it('does not take over a half-written name that goes away because something was undone', async () => {
        const page = await changed('depth');
        const field = page.find('Name in the data');
        await page.type(field, 'depth_feet');
        // Chromium says that a field has lost the keyboard when it goes away.
        page.editor.undo();
        await settle();
        field.dispatchEvent(new FocusEvent('blur'));
        await settle();
        expect(page.editor.outline.byName.has('depth_feet')).toBe(false);
        expect(page.editor.canRedo).toBe(true);
    });
});

describe('Escape', () => {
    it('is not for the page while a letter is put together', async () => {
        const page = await show('depth');
        const field = page.find('Wording of the question');
        field.focus();
        await page.press({ key: 'Escape', isComposing: true });
        expect(document.activeElement === field).toBe(true);
        // Nor does it empty a search.
        const search = page.find('Search the questions');
        await page.type(search, 'wa');
        await page.press({ key: 'Escape', isComposing: true });
        expect(search.value).toBe('wa');
        await page.press('Escape');
        field.focus();
        await page.press('Escape');
        expect(page.at()).toBe('depth');
    });

    it('leaves the search for an earlier question, and only then the question', async () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['select_one yn', 'here', 'Is it here?'],
                ['select_one yn', 'state', 'Does it give water?'],
            ]),
            sheet('choices', 'list_name | name | label', [['yn', 'yes', 'Yes']]),
        );
        const page = await show('state', { form });
        page.find('Show only those that belong to an earlier answer').click();
        await settle();
        const search = document.activeElement!;
        expect(search.getAttribute('role')).toBe('combobox');
        await page.press({ key: 'Escape', isComposing: true });
        expect(document.activeElement === search).toBe(true);
        await page.press('Escape');
        expect(document.activeElement!.textContent).toContain('Show only those');
        await page.press('Escape');
        expect(page.at()).toBe('state');
    });

    it('closes the list of a field first, and leaves the question the second time', async () => {
        const page = await show('depth');
        const field = page.find('Type of answer');
        field.focus();
        await page.press('Escape');
        expect(document.activeElement === field).toBe(true);
        await page.press('Escape');
        expect(page.at()).toBe('depth');
        // Every list anew.
        field.focus();
        await page.press('Escape', 'Tab', 'Escape');
        expect(document.activeElement === field).toBe(true);
    });
});

describe('Finding a line by how it begins', () => {
    it('goes on after a space, and selects nothing', async () => {
        const page = await show('owner');
        page.line('owner').focus();
        await page.press('h', 'o', 'w', ' ', 'm');
        expect(page.at()).toBe('users');
        expect(page.root.querySelector('[role="treeitem"][aria-selected="true"]')).toBeNull();
    });

    it('takes a letter back with Backspace, as keyboards for Bangla do, and deletes no question', async () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['text', 'owner', 'মালিক কে?'],
                ['text', 'where', 'কোথায়?'],
                ['text', 'open', 'খোলা কি?'],
            ]),
        );
        const page = await show('owner', { form });
        page.line('owner').focus();
        await page.press('ক', 'Backspace', 'খ');
        expect(page.at()).toBe('open');
        await page.press('Backspace', 'Backspace');
        expect(page.editor.book).toBe(form);
    });
});

describe('The page of a question on a phone', () => {
    it('says when something is not saved', async () => {
        const page = await show('depth', { width: 390 });
        expect(page.root.querySelector('.build-page-bar h1')!.textContent).toBe('Question 2 of 4');
        expect(page.root.querySelector('.save-state')!.textContent).toBe('Saved');
        Object.assign(page.session, { saving: 'refused', refusal: 'No right to change it' });
        await settle();
        expect(page.find('Not saved: read more').textContent.trim()).toBe('Not saved');
        expect(page.root.querySelector('.save-state [role="status"]')!.textContent).toBe('Not saved');
    });

    it('has a way back in its menu', async () => {
        const page = await show('depth', { width: 390 });
        const { book: before } = page.editor;
        await page.type(page.find('Wording of the question'), 'How deep?');
        page.find('More options').click();
        await settle();
        [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')]
            .find((el) => el.textContent!.includes('Undo'))!
            .click();
        await settle();
        expect(page.editor.book).toBe(before);
    });
});

describe('The message that offers to undo', () => {
    const gone = async () => {
        const page = await show('depth');
        page.line('depth').focus();
        await page.press('Delete');
        expect(snack.value?.text).toBe('“How deep is it?” is deleted');
        return page;
    };

    it('goes with the page, whose form nobody sees any more', async () => {
        await gone();
        close();
        expect(snack.value).toBeNull();
    });

    it('leaves the message of another page alone', async () => {
        await gone();
        showSnack('2 records deleted', { label: 'Undo', run: () => {} });
        close();
        expect(snack.value?.text).toBe('2 records deleted');
    });

    it('is there for the second question as well when two are deleted one after the other', async () => {
        const page = await gone();
        await page.press('Delete');
        expect(snack.value?.text).toBe('“How many use it?” is deleted');
        snack.value!.action!.run();
        await settle();
        expect(page.editor.outline.byName.has('users')).toBe(true);
        expect(snack.value).toBeNull();
    });
});

describe('The table for translating', () => {
    const form = book(
        sheet(
            'survey',
            'type | name | label::English (en) | label::Bangla (bn) | label::French (fr) | label::Arabic (ar)',
            [
                ['text', 'a', 'One', '', 'Un', ''],
                ['text', 'b', 'Two', 'দুই', '', ''],
                ['text', 'c', 'Three', 'তিন', 'Trois', ''],
            ],
        ),
    );
    const names = (page: Awaited<ReturnType<typeof show>>) =>
        [...page.root.querySelectorAll('.wordings-kind code')].map((el) => el.textContent);
    const into = (page: Awaited<ReturnType<typeof show>>) =>
        page.find<HTMLSelectElement>('Into').selectedOptions[0]!.textContent.trim();

    it('shows what is missing in its languages, also when one of them is another now', async () => {
        const page = await show('', { form, part: 'languages' });
        expect([into(page), names(page)]).toEqual(['Bangla (bn)', ['a']]);
        page.editor.change((now) => removeLanguage(now, 'Bangla (bn)'));
        await settle();
        expect([into(page), names(page)]).toEqual(['French (fr)', ['b']]);
    });

    it('stays with the languages that somebody has chosen when others go or come first', async () => {
        const page = await show('', { form, part: 'languages' });
        const select = page.find<HTMLSelectElement>('Into');
        select.selectedIndex = 2;
        select.dispatchEvent(new Event('change', { bubbles: true }));
        await settle();
        expect([into(page), names(page)]).toEqual(['French (fr)', ['b']]);
        page.editor.change((now) => removeLanguage(now, 'Bangla (bn)'));
        await settle();
        expect([into(page), names(page)]).toEqual(['French (fr)', ['b']]);
        page.editor.change((now) => setMainLanguage(now, 'French (fr)'));
        await settle();
        expect([into(page), names(page)]).toEqual(['French (fr)', ['b']]);
    });
});
