// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { createApp, h, nextTick, reactive, shallowReactive, shallowRef, type VNodeRef } from 'vue';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import type { Problem, Workbook } from '@/converter/types';
import { problemText } from '@/console/areas/builder/choices/shown';
import { checkForm } from '@/console/areas/builder/checks';
import { createEditor, type Editor, editorKey } from '@/console/areas/builder/editor';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { located } from '@/console/areas/builder/model/problems';
import { columnsOf, idOf, sheetOf, textOf } from '@/console/areas/builder/model/sheets';
import { type Places, placesKey } from '@/console/areas/builder/place';
import QuestionPanel from '@/console/areas/builder/QuestionPanel.vue';
import { type Found, type Session, sessionKey } from '@/console/areas/builder/session';
import SettingsPanel from '@/console/areas/builder/SettingsPanel.vue';
import { builderWords } from '@/console/areas/builder/words';
import { f } from '@/console/areas/forms/words';
import { t } from '@/fill/wording';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import PageOverlays from '@/ui/PageOverlays.vue';
import { closeSnack, snack } from '@/ui/snackbar';
import { book, column, id, sheet, table } from './forms';
import { sampleForms } from './panelSamples';

const samples = await sampleForms();

beforeAll(() => startStrings([common, errors, f, t, builderWords as never]));

const problem: Problem = { code: 'label_missing', severity: 'error', args: { name: 'x' } };

type Panel = { focus(key?: string, language?: string | null): boolean | void } | null;
const settle = async () => {
    for (let i = 0; i < 4; i++) await nextTick();
};

let close = () => {};
afterEach(() => close());

/** Both panels beside each other as on the page, with the open item of the editor. */
async function show(form: Workbook, open: string | number, { published = [] as string[] } = {}) {
    close();
    const editor = createEditor(form);
    editor.open = typeof open === 'number' ? open : id(form, open);
    const language = columnsOf(sheetOf(form, 'survey')!).find((c) => c?.key === 'label')?.language;
    editor.language = language ?? null;
    const files = shallowReactive<{ name: string; file?: File }[]>([]);
    const session = reactive({
        problems: [] as Found[],
        files,
        published: { names: new Set(published), versions: [], formId: '' },
        addFiles: (more: File[]) => void files.push(...more.map((file) => ({ name: file.name, file }))),
        addressOf: async () => null,
        had: new Map(),
        lists: [],
        contentOf: async (name: string) => files.find((x) => x.name === name)?.file ?? null,
    });
    const went: unknown[] = [];
    const places: Places = {
        part: 'questions',
        go: (part) => void went.push(part),
        open: (to) => void went.push(to),
        show: (spot) => void went.push(spot),
        add: (at) => void went.push(at),
    };
    const question = shallowRef<Panel>(null);
    const settings = shallowRef<Panel>(null);
    const into = (panel: typeof question): VNodeRef =>
        ((el: Panel) => void (panel.value = el)) as unknown as VNodeRef;
    const root = document.body.appendChild(document.createElement('div'));
    const wrong: unknown[] = [];
    const app = createApp({
        render: () => [
            h('main', [h(QuestionPanel, { ref: into(question), key: editor.open! })]),
            h('aside', [h(SettingsPanel, { ref: into(settings), key: editor.open! })]),
            h(PageOverlays),
        ],
    });
    app.config.errorHandler = (error) => void wrong.push(error);
    app.config.warnHandler = (warning) => void wrong.push(warning);
    app.provide(editorKey, editor);
    app.provide(sessionKey, session as unknown as Session);
    app.provide(placesKey, places);
    app.mount(root);
    await settle();
    // Vue passes over a click in the same millisecond in which its button came to be.
    const now = Date.now();
    while (Date.now() === now);
    close = () => {
        close = () => {};
        app.unmount();
        root.remove();
    };

    const all = <E extends HTMLElement>(selector: string) => [...root.querySelectorAll<E>(selector)];
    const named = (el: HTMLElement) =>
        (el.getAttribute('aria-label') ?? '') ||
        [...((el as HTMLInputElement).labels ?? [])].map((label) => label.textContent).join(' ') ||
        el.textContent;
    const page = {
        editor,
        session,
        went,
        wrong,
        question,
        settings,
        all,
        text: () => root.textContent!.replace(/\s+/g, ' '),
        /** A field or button by its name. */
        find<E extends HTMLElement = HTMLInputElement>(name: string): E {
            const found = all<E>('input, textarea, select, button').find((el) => named(el)!.trim() === name);
            if (!found) throw new Error(`Nothing is called "${name}": ${page.text()}`);
            return found;
        },
        async press(name: string) {
            page.find<HTMLButtonElement>(name).click();
            await settle();
        },
        async open(setting: string) {
            const button = all('.q-setting-button').find((el) => el.textContent!.trim().startsWith(setting))!;
            if (button.getAttribute('aria-expanded') === 'false') button.click();
            await settle();
        },
        async type(name: string, text: string) {
            const field = page.find(name);
            field.focus();
            for (let n = 1; n <= text.length; n++) {
                field.value = text.slice(0, n);
                field.dispatchEvent(new Event('input', { bubbles: true }));
                await nextTick();
            }
            return field;
        },
        async leave(field: HTMLElement) {
            field.dispatchEvent(new Event('change', { bubbles: true }));
            field.blur();
            await settle();
        },
        async key(field: HTMLElement, key: string) {
            field.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
            await settle();
        },
        async choose(name: string, value: string) {
            const select = all<HTMLSelectElement>('select').find((el) => named(el)!.trim() === name)!;
            select.value = value;
            select.dispatchEvent(new Event('change', { bubbles: true }));
            await settle();
        },
    };
    return page;
}
const survey = (editor: Editor) => table(editor.book);

/** Everything but one row of the survey, and that row without some of its cells. */
function changedIn(before: Workbook, after: Workbook, item: number): string[] {
    const [was, is] = [sheetOf(before, 'survey')!, sheetOf(after, 'survey')!];
    before.sheets.forEach((one, i) => one === was || expect(after.sheets[i]).toBe(one));
    is.rows.forEach((row, i) => idOf(row) === item || expect(row).toBe(was.rows[i]));
    const row = is.rows.find((one) => idOf(one) === item)!;
    const old = was.rows.find((one) => idOf(one) === item)!;
    const cells = (from: typeof is, line: typeof row) =>
        new Map(from.columns.map((c, i) => [`${textOf(c.header)}#${i}`, line.cells[i] ?? null]));
    const now = cells(is, row);
    return [...cells(was, old)].flatMap(([name, cell]) =>
        JSON.stringify(now.get(name)) === JSON.stringify(cell) ? [] : [name],
    );
}

describe('the wording', () => {
    const form = book(
        sheet('survey', 'Type | Name | Caption::English (en) | Caption::বাংলা (bn) | hint | my notes', [
            ['text', 'a', 'Name', '', 'As on the card', 'x'],
            ['text', 'b', 'Hello ${a}', 'হ্যালো ${a}'],
        ]),
    );

    it('is written where it stands, in the language on screen, also under an older column name', async () => {
        const page = await show(form, 'a');
        page.editor.language = 'বাংলা (bn)';
        await settle();
        expect(page.text()).toContain('Name');
        await page.type('Wording of the question', 'আপনার নাম কী?');
        expect(survey(page.editor)[1]).toBe('text | a | Name | আপনার নাম কী? | As on the card | x');
        page.editor.undo();
        expect(page.editor.book).toBe(form);
        expect(page.wrong).toEqual([]);
    });

    it('keeps the space after a word while somebody goes on typing', async () => {
        const page = await show(form, 'a');
        const field = await page.type('Wording of the question', 'Two ');
        expect(field.value).toBe('Two ');
        expect(column(page.editor.book, 'label')[0]).toBe('Two');
    });

    it('keeps that space too when an answer is put in behind it', async () => {
        const page = await show(form, 'b');
        const insert = async () => {
            page.find('Show an earlier answer in the text').click();
            await settle();
            document.querySelector<HTMLElement>('dialog[open] [role="combobox"]')!.click();
            await settle();
            document.querySelector<HTMLElement>('[role="option"]')!.click();
            await settle();
        };
        const field = await page.type('Wording of the question', 'Hello ');
        field.setSelectionRange(6, 6);
        // In a browser the field is drawn again, without the space, between these two.
        field.dispatchEvent(new FocusEvent('blur'));
        await settle();
        field.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
        await insert();
        expect(column(page.editor.book, 'label')[1]).toBe('Hello ${a}');
        // What has been undone meanwhile does not come back with it.
        page.editor.undo();
        page.editor.undo();
        await settle();
        await insert();
        expect(column(page.editor.book, 'label')[1]).toBe('Hello ${a}${a}');
    });

    it('leads whoever hears that it is wrong to what is wrong', async () => {
        const page = await show(form, 'b');
        const field = page.find('Wording of the question');
        expect(field.getAttribute('aria-describedby')).toBeNull();
        page.session.problems = [
            { problem, spot: { id: id(form, 'b'), key: 'label', language: 'English (en)' } },
        ];
        await settle();
        expect(field.getAttribute('aria-invalid')).toBe('true');
        const why = document.getElementById(field.getAttribute('aria-describedby')!);
        expect(why?.textContent).toBe(problemText(problem));
    });

    it('is there in all languages below each other when somebody wants that', async () => {
        const page = await show(form, 'a');
        page.find('Languages shown here: English (en)').click();
        await settle();
        [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')]
            .find((el) => el.textContent!.includes('All languages'))!
            .click();
        await settle();
        await page.type('Wording of the question: বাংলা (bn)', 'নাম');
        expect(survey(page.editor)[1]).toBe('text | a | Name | নাম | As on the card | x');
        page.find('Languages shown here: All languages').click();
        await settle();
        document.querySelector<HTMLElement>('[role^="menuitem"]')!.click();
        await settle();
        expect(page.all('main textarea')).toHaveLength(2);
    });

    it('says which answer stands in it', async () => {
        const page = await show(form, 'b');
        expect(page.text()).toContain('“${a}” becomes the answer to “Name”.');
    });
});

describe('the name', () => {
    const form = book(
        sheet('survey', 'type | name | label | relevant', [
            ['integer', 'নাম', 'Age'],
            ['text', 'b', 'You are ${নাম}', '${নাম} > 5'],
        ]),
    );

    it('changes everywhere at once, when the field is left', async () => {
        const page = await show(form, 'নাম');
        const field = await page.type('Name in the data', 'age');
        expect(page.editor.book).toBe(form);
        await page.leave(field);
        expect(survey(page.editor)).toEqual([
            'type | name | label | relevant',
            'integer | age | Age',
            'text | b | You are ${age} | ${age} > 5',
        ]);
    });

    it('is not taken when it cannot be one or belongs to another question, and says why', async () => {
        const page = await show(form, 'নাম');
        for (const [name, why] of [
            ['two words', 'Use letters'],
            ['', 'Write a name'],
            ['b', 'is called “b” already'],
        ] as const) {
            const field = page.find('Name in the data');
            field.value = name;
            field.dispatchEvent(new Event('input', { bubbles: true }));
            await page.key(field, 'Enter');
            expect(page.text()).toContain(why);
            expect(field.getAttribute('aria-invalid')).toBe('true');
        }
        await page.key(page.find('Name in the data'), 'Escape');
        expect(page.find('Name in the data').value).toBe('নাম');
        expect(page.editor.book).toBe(form);
    });

    it('says that the old one stays when somebody goes on with a name that was refused', async () => {
        const page = await show(form, 'নাম');
        closeSnack();
        await page.leave(await page.type('Name in the data', 'two words'));
        expect(snack.value).toBeNull();
        close();
        expect(snack.value?.text).toBe('“two words” cannot be taken as a name. It is still “নাম”.');
        closeSnack();
        await show(form, 'নাম');
        close();
        expect(snack.value).toBeNull();
    });

    it('asks once before it changes a name that is in records already', async () => {
        const page = await show(form, 'নাম', { published: ['নাম'] });
        const field = await page.type('Name in the data', 'age');
        await page.key(field, 'Enter');
        await page.leave(field);
        expect(document.querySelectorAll('dialog[open]')).toHaveLength(1);
        expect(document.querySelector('dialog[open]')!.textContent).toContain('new column “age”');
        [...document.querySelectorAll<HTMLElement>('dialog[open] button')]
            .find((el) => el.textContent!.includes('Cancel'))!
            .click();
        await settle();
        expect(page.editor.book).toBe(form);
        expect(page.find('Name in the data').value).toBe('নাম');
    });

    it('leads to every place that uses it', async () => {
        const page = await show(form, 'নাম');
        await page.press('Used in 2 places');
        page.all('.q-uses button')[1]!.click();
        expect(page.went).toEqual([expect.objectContaining({ id: id(form, 'b'), key: 'relevant' })]);
    });
});

describe('the settings', () => {
    it('switch an answer to needed and back, and leave a condition in place', async () => {
        const form = book(
            sheet('survey', 'type | name | label | bind::required', [
                ['text', 'a', 'A'],
                ['text', 'b', 'B', "${a} = 'x'"],
                ['text', 'c', 'C', 'true()'],
            ]),
        );
        const page = await show(form, 'a');
        await page.press('An answer is needed');
        expect(survey(page.editor)[1]).toBe('text | a | A | yes');
        expect(page.text()).toContain('What people read when there is no answer');
        await page.press('An answer is needed');
        expect(page.editor.book).toEqual(form);

        const other = await show(form, 'b');
        expect(other.find('An answer is needed').checked).toBe(true);
        expect(other.text()).toContain('An answer is needed if');
        await other.press('In every case');
        expect(survey(other.editor)[2]).toBe('text | b | B | yes');
        expect((await show(form, 'c')).find('An answer is needed').checked).toBe(true);
    });

    it('leave an answer needed when somebody wants a condition and writes none', async () => {
        const form = book(
            sheet('survey', 'type | name | label | required', [
                ['text', 'a', 'A', 'yes'],
                ['text', 'b', 'B'],
            ]),
        );
        const page = await show(form, 'a');
        await page.press('Only in some cases');
        expect(page.find('An answer is needed').checked).toBe(true);
        // Nor is it for as long as they are at it: the page can be left and the form published from here.
        expect(page.editor.book).toBe(form);
        await page.press('Add a condition');
        expect(page.editor.book).toBe(form);
        page.editor.open = id(form, 'b');
        await settle();
        expect(page.editor.book).toBe(form);
    });

    it('take a condition once it is complete, and leave the answer needed while another is written', async () => {
        const form = book(
            sheet('survey', 'type | name | label | required', [
                ['integer', 'n', 'How many?'],
                ['text', 'a', 'A', '${n} > 3'],
            ]),
        );
        const page = await show(form, 'a');
        const field = page.find('Number');
        field.value = '';
        field.dispatchEvent(new Event('input', { bubbles: true }));
        await settle();
        expect(survey(page.editor)[2]).toBe('text | a | A | yes');
        expect(field.isConnected).toBe(true);
        expect(page.text()).toContain('An answer is needed if');
        await page.type('Number', '5');
        expect(survey(page.editor)[2]).toBe('text | a | A | ${n} > 5');
        await page.press('In every case');
        await page.press('Only in some cases');
        expect(survey(page.editor)[2]).toBe('text | a | A | yes');
    });

    it('say closed what is set, in words', async () => {
        const form = book(
            sheet('survey', 'type | name | label | relevant | appearance | default | parameters', [
                ['integer', 'n', 'How many?'],
                ['text', 'a', 'A', '${n} > 3', 'multiline w2', 'Dhaka', 'rows=4 mine=1'],
            ]),
        );
        const page = await show(form, 'a');
        const said = page.all('.q-setting-button').map((el) => el.textContent!.replace(/\s+/g, ' ').trim());
        expect(said).toContain('Show only if“How many?” is more than 3');
        expect(said).toContain('LookSeveral lines · w2');
        expect(said).toContain('Answer at the startDhaka');
        expect(said).toContain('DetailsHeight in lines: 4 · mine=1');
        expect(said).toContain('Only to readPeople can change the answer');
    });

    it('stay open in the next question', async () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['text', 'a', 'A'],
                ['text', 'b', 'B'],
            ]),
        );
        const page = await show(form, 'a');
        await page.open('Look');
        page.editor.open = id(form, 'b');
        await settle();
        await page.choose('Look', 'multiline');
        expect(survey(page.editor)[2]).toBe('text | b | B | multiline');
        page.all('.q-setting-button[aria-expanded="true"]').forEach((el) => el.click());
    });

    it('write the ends of a scale one by one, also with Bangla digits', async () => {
        const form = book(
            sheet('survey', 'type | name | label | parameters', [
                ['range', 'a', 'A', 'start = 1, end=5 mine=2'],
            ]),
        );
        const page = await show(form, 'a');
        await page.type('To', '২০');
        expect(survey(page.editor)[1]).toBe('range | a | A | start = 1, end=20 mine=2');
        await page.type('In steps of', '0,5');
        expect(survey(page.editor)[1]).toBe('range | a | A | start = 1, end=20 mine=2 step=0.5');
    });

    it('ask a repeat a number of times, or as often as an answer says', async () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['begin_repeat', 'r', 'R'],
                ['text', 'a', 'A'],
                ['end_repeat'],
            ]),
        );
        const page = await show(form, 'r');
        await page.choose('How many times', 'fixed');
        expect(page.editor.book).toBe(form);
        await page.type('Number of times', '৩');
        expect(column(page.editor.book, 'repeat_count')).toEqual(['3', '', '']);
        await page.choose('How many times', 'people');
        expect(column(page.editor.book, 'repeat_count')).toEqual(['', '', '']);
        await page.choose('Asked', 'begin_group');
        expect(column(page.editor.book, 'type')).toEqual(['begin_group', 'text', 'end_group']);
    });

    it('show every column that nobody knows, and write it', async () => {
        const form = book(
            sheet('survey', 'type | name | label | কার জন্য | kuid', [['text', 'a', 'A', 'সবার', 'k1']]),
        );
        const page = await show(form, 'a');
        await page.open('Other columns');
        await page.type('কার জন্য', 'রিনা');
        expect(survey(page.editor)[1]).toBe('text | a | A | রিনা | k1');
    });
});

describe('the day that a question begins with', () => {
    it('keeps its field when nobody can read what was typed', async () => {
        const form = book(
            sheet('survey', 'type | name | label | default', [['date', 'day', 'Day', '2026-12-26']]),
        );
        const page = await show(form, 'day');
        await page.open('Answer at the start');
        const day = () => page.all<HTMLInputElement>('.ui-box-date input')[0]!;
        const write = async (text: string) => {
            day().value = text;
            day().dispatchEvent(new Event('input', { bubbles: true }));
            await page.leave(day());
        };
        for (const text of ['the day after', '27 Dec']) {
            await write(text);
            expect(day().value).toBe(text);
            expect(page.text()).toContain('Write the day, month and year');
        }
        await write('27/12/2026');
        expect(survey(page.editor)[1]).toBe('date | day | Day | 2026-12-27');
        expect(page.wrong).toEqual([]);
    });
});

describe('going through a list with the arrow keys, which takes everything on the way', () => {
    const form = book(
        sheet(
            'survey',
            'type | name | label | required | constraint | constraint_message | appearance | parameters | default | relevant',
            [
                ['text', 'a', 'A', 'yes', '. > 2', 'More', 'multiline', 'rows=4'],
                ['date', 'day', 'Day', '', '', '', 'month-year', '', '2026-12-26'],
                ['text', 'b', 'B', '', '', '', '', '', '', "${a} = 'Rahima'"],
                ['range', 'r', 'R', '', '', '', 'vertical no-ticks'],
            ],
        ),
    );

    it('keeps what a type on the way has no place for', async () => {
        const page = await show(form, 'a');
        for (const type of ['note', 'integer']) await page.choose('Type of answer', type);
        expect(survey(page.editor)[1]).toBe('integer | a | A | yes | . > 2 | More');
        for (const type of ['select_one', 'note', 'text']) await page.choose('Type of answer', type);
        expect(page.editor.book).toBe(form);
        // Also when a step has been taken back, and not when something else was changed since.
        for (const type of ['note', 'integer']) await page.choose('Type of answer', type);
        page.editor.undo();
        await settle();
        await page.choose('Type of answer', 'text');
        expect(page.editor.book).toBe(form);
        await page.choose('Type of answer', 'note');
        await page.type('The text to read', 'B');
        await page.choose('Type of answer', 'text');
        expect(survey(page.editor)[1]).toBe('text | a | B');
    });

    it('keeps the number of a repeat, what a look is combined with, and the day at the start', async () => {
        const repeat = book(
            sheet('survey', 'type | name | label | repeat_count', [
                ['begin_repeat', 'r', 'R', '3'],
                ['text', 'a', 'A'],
                ['end_repeat'],
            ]),
        );
        const times = await show(repeat, 'r');
        for (const to of ['people', 'fixed']) await times.choose('How many times', to);
        expect(times.editor.book).toBe(repeat);

        const look = await show(form, 'r');
        await look.open('Look');
        for (const to of ['', 'vertical']) await look.choose('Look', to);
        expect(look.editor.book).toBe(form);

        const day = await show(form, 'day');
        await day.open('Answer at the start');
        for (const to of ['The day on which the form is filled in', 'A certain day']) await day.press(to);
        expect(day.editor.book).toBe(form);
        look.all('.q-setting-button[aria-expanded="true"]').forEach((el) => el.click());
    });

    it('keeps the value of a condition', async () => {
        const page = await show(form, 'b');
        await page.open('Show only if');
        for (const to of ['ne', 'length_ge', 'filled', 'eq']) await page.choose('Comparison', to);
        expect(survey(page.editor)[3]).toContain("${a} = 'Rahima'");
    });
});

describe('a condition that looks for a number among choices', () => {
    const asking = (relevant: string, more = 0) =>
        book(
            sheet('survey', 'type | name | label | relevant', [
                ['select_multiple crops', 'crops', 'Which crops?'],
                ['integer', 'n', 'How many?'],
                ['text', 'why', 'Why?', relevant],
            ]),
            sheet('choices', 'list_name | name | label', [
                ['crops', '1', 'Rice'],
                ['crops', '2', 'Jute'],
                ...Array.from({ length: more }, (_, i) => ['crops', `${i + 3}`, `Crop ${i + 3}`]),
            ]),
        );
    /** The panels, with everything that is wrong with the form as it is now. */
    async function look(form: Workbook) {
        const page = await show(form, 'why');
        const check = async () => {
            const { book: now } = page.editor;
            page.session.problems = [...located(now, checkForm(now, []))];
            await settle();
        };
        await check();
        await page.open('Show only if');
        return { ...page, check };
    }
    const wrong = (page: { all: (selector: string) => HTMLElement[] }) =>
        page.all('.rule [aria-invalid="true"]').length;

    it('shows what is wrong, and is put right when somebody chooses the same choice again', async () => {
        const page = await look(asking('selected(${crops}, 1)'));
        expect(page.text()).toContain('With a number, the form stops with an error on a phone.');
        expect(page.text()).toContain('Choose “Rice” again.');
        expect(wrong(page)).toBe(1);
        // A list in a browser says nothing when the choice that it shows is chosen again.
        const select = page.find<HTMLSelectElement>('Choice');
        expect(select.selectedOptions[0]?.textContent!.trim()).toBe('Choose an answer');
        await page.choose('Choice', '1');
        expect(column(page.editor.book, 'relevant')[2]).toBe("selected(${crops}, '1')");
        await page.check();
        expect(page.session.problems).toEqual([]);
        expect(page.text()).not.toContain('again.');
        expect(wrong(page)).toBe(0);
        expect(page.find<HTMLSelectElement>('Choice').value).toBe('1');
        page.editor.undo();
        await page.check();
        expect(wrong(page)).toBe(1);
        expect(page.wrong).toEqual([]);
    });

    it('is put right in the same way in a list with a search', async () => {
        const page = await look(asking('selected(${crops}, 1)', 40));
        expect(wrong(page)).toBe(1);
        page.find('Choice').click();
        await settle();
        const rice = [...document.querySelectorAll<HTMLElement>('[role="option"]')];
        rice.find((el) => el.textContent!.trim() === 'Rice')!.click();
        await settle();
        expect(column(page.editor.book, 'relevant')[2]).toBe("selected(${crops}, '1')");
        expect(wrong(page)).toBe(0);
    });

    it('says so for a choice that is gone and for the answer to a question as well', async () => {
        const gone = await look(asking('selected(${crops}, 7)'));
        expect(gone.text()).toContain('With a number, the form stops with an error on a phone.');
        expect(gone.text()).toContain('“7” is not among the choices of this question.');
        await gone.choose('Choice', '2');
        expect(column(gone.editor.book, 'relevant')[2]).toBe("selected(${crops}, '2')");
        const answer = await look(asking('selected(${crops}, ${n})'));
        expect(answer.text()).toContain('“n” is a number, but only a text can be looked for here.');
        const right = await look(asking("selected(${crops}, '1')"));
        expect(right.text()).not.toContain('on a phone');
        expect(wrong(right)).toBe(0);
    });
});

describe('forms with mistakes', () => {
    it('show a group without an end, and end it', async () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['begin_group', 'g', 'G'],
                ['text', 'a', 'A'],
            ]),
        );
        const page = await show(form, 'g');
        page.all<HTMLButtonElement>('.ui-banner button')[0]!.click();
        await settle();
        expect(column(page.editor.book, 'type')).toEqual(['begin_group', 'text', 'end_group']);
        expect(page.all('.ui-banner')).toEqual([]);
    });

    it('show an end without a beginning, and take it away', async () => {
        const form = book(
            sheet('survey', 'type | name | label', [['text', 'a', 'A'], ['end_group'], ['text', 'b', 'B']]),
        );
        const page = await show(form, outlineOf(form).all[1]!.id);
        page.all<HTMLButtonElement>('.ui-banner button')[0]!.click();
        await settle();
        expect(column(page.editor.book, 'type')).toEqual(['text', 'text']);
    });

    it('show a type that nobody knows, and offer the others', async () => {
        const form = book(sheet('survey', 'type | name | label', [['telepathy', 'a', 'A']]));
        const page = await show(form, 'a');
        expect(page.text()).toContain('does not know the type “telepathy”');
        await page.choose('Type of answer', 'text');
        expect(survey(page.editor)[1]).toBe('text | a | A');
    });
});

describe('choices from a table', () => {
    const asking = (type: string, more: string[] = []) =>
        book(
            sheet('survey', 'type | name | label | parameters', [
                [type, 'village', 'Which village?', ...more],
            ]),
        );
    const plain = 'name,label\nuttar_char,Uttar Char\n';
    const own = 'id,village,union,near to\n7,Uttar Char,Char Union,the river\n';
    /** Gives a file to the only field for files that is open. */
    async function bring(page: Awaited<ReturnType<typeof show>>, name: string, text: string) {
        const input = document.querySelector<HTMLInputElement>('dialog[open] input[type="file"]')!;
        Object.defineProperty(input, 'files', { value: [new File([text], name)], configurable: true });
        input.dispatchEvent(new Event('change', { bubbles: true }));
        await settle();
        await vi.waitFor(() => expect(page.wrong).toEqual([]));
    }

    it('come after the table has been chosen, whose file gets a name that the form can say', async () => {
        const page = await show(asking('select_one_from_file'), 'village');
        expect(page.text()).toContain('Choose the table with the choices');
        expect(page.text()).not.toContain('come from the file');
        await page.press('Choose the table');
        // Lists that stand in the form are for other questions.
        expect(document.querySelector('dialog[open]')!.textContent).not.toContain('Lists of this form');
        await bring(page, 'Villages of Uttar Char.csv', plain);
        expect(column(page.editor.book, 'type')).toEqual(['select_one_from_file Villages_of_Uttar_Char.csv']);
        expect(page.session.files.map((x) => x.name)).toEqual(['Villages_of_Uttar_Char.csv']);
        expect(page.text()).toContain('The file is there.');
        expect(page.text()).not.toContain('Column with the code');
        // Another file never takes the place of one that a question may use.
        await page.press('Use other choices');
        await bring(page, 'Villages of Uttar Char.csv', `${plain}majhipara,Majhipara\n`);
        expect(column(page.editor.book, 'type')).toEqual([
            'select_one_from_file Villages_of_Uttar_Char_2.csv',
        ]);
        expect(page.session.files).toHaveLength(2);
    });

    it('can be put right when the name of the file has a space', async () => {
        const page = await show(asking('select_multiple_from_file My villages.csv'), 'village');
        page.session.files.push({ name: 'My villages.csv', file: new File([plain], 'My villages.csv') });
        await settle();
        expect(page.text()).not.toContain('does not know the type');
        expect(page.text()).toContain('has a space in it');
        expect(page.find('Type of answer').value).toBe('select_multiple_from_file');
        await page.press('Use other choices');
        const line = [...document.querySelectorAll<HTMLElement>('dialog[open] button')];
        line.find((el) => el.textContent!.includes('My villages.csv'))!.click();
        await vi.waitFor(() =>
            expect(column(page.editor.book, 'type')).toEqual(['select_multiple_from_file My_villages.csv']),
        );
        await settle();
        expect(page.text()).toContain('The file is there.');
    });

    it('come from the columns that somebody names when the table has others', async () => {
        const page = await show(asking('select_one_from_file villages.csv', ['randomize=true']), 'village');
        page.session.files.push({ name: 'villages.csv', file: new File([own], 'villages.csv') });
        await vi.waitFor(() => expect(page.text()).toContain('Say in which columns'));
        // A name with a space cannot stand in the form.
        const code = page.find<HTMLSelectElement>('Column with the code');
        expect([...code.options].filter((x) => !x.disabled).map((x) => x.value)).toEqual([
            'id',
            'village',
            'union',
        ]);
        expect(page.text()).toContain('near to');
        await page.choose('Column with the code', 'id');
        expect(page.text()).toContain('Say in which columns');
        await page.choose('Column with the wording', 'village');
        expect(column(page.editor.book, 'parameters')).toEqual(['randomize=true value=id label=village']);
        expect(page.text()).not.toContain('Say in which columns');
        expect(page.find<HTMLSelectElement>('Column with the wording').value).toBe('village');
    });
});

describe('the lines of another program', () => {
    it('are a table, cell by cell', async () => {
        const [, form] = samples.find(([name]) => name === 'kobo_rating')!;
        const page = await show(form, 'often');
        const cell = page.find('label, line 3');
        cell.value = 'থালা ধোয়ার আগে?';
        cell.dispatchEvent(new Event('input', { bubbles: true }));
        await settle();
        const rows = sheetOf(form, 'survey')!.rows;
        const line = rows.findIndex((row) => row.cells.some((c) => textOf(c) === 'boil'));
        expect(changedIn(form, page.editor.book, idOf(rows[line]!))).toEqual(['label#2']);
    });
});

describe.each(samples)('%s', (_, form) => {
    if (!sheetOf(form, 'survey')) return it('has no questions', () => expect(form.sheets).toBeDefined());
    // Questions of the same type with the same cells filled in are looked at once.
    const kinds = new Map(
        outlineOf(form).all.map((item) => [
            [item.type, ...sheetOf(form, 'survey')!.rows[item.row]!.cells.map((x) => !!textOf(x))].join(),
            item,
        ]),
    );
    const items = [...kinds.values()];

    it('stays as it is when somebody only looks at it and goes through its fields', async () => {
        for (const item of items) {
            const page = await show(form, item.id);
            page.all('.q-setting-button[aria-expanded="false"]').forEach((el) => el.click());
            await settle();
            for (const field of page.all('input, textarea, select')) {
                field.focus();
                field.blur();
            }
            await settle();
            expect(page.wrong, item.name).toEqual([]);
            expect(page.editor.book, item.name).toBe(form);
        }
    });

    it('has a field for everything that a row says, and a place for every mistake', async () => {
        const sheetNow = sheetOf(form, 'survey')!;
        for (const item of items) {
            const page = await show(form, item.id);
            page.all('.q-setting-button[aria-expanded="false"]').forEach((el) => el.click());
            await settle();
            const values = page
                .all<HTMLInputElement>('input, textarea, select')
                .map((el) => (el.type === 'checkbox' ? '' : el.value));
            const said = `${values.join('\n')}\n${page.text()}`;
            for (const [at, meaning] of columnsOf(sheetNow).entries()) {
                const text = textOf(sheetNow.rows[item.row]!.cells[at]);
                if (!text) continue;
                const key = meaning?.key ?? '';
                // Shown as a switch, in words, or in another language than the one on screen.
                if (['type', 'required', 'read_only', 'disabled', 'autoplay', 'trigger'].includes(key))
                    continue;
                if (
                    [
                        'relevant',
                        'constraint',
                        'default',
                        'appearance',
                        'parameters',
                        'choice_filter',
                    ].includes(key)
                )
                    continue;
                if (meaning?.language && meaning.language !== page.editor.language) continue;
                expect(said, `${item.name}: ${key || textOf(sheetNow.columns[at]!.header)}`).toContain(text);
            }
            for (const [at, meaning] of columnsOf(sheetNow).entries()) {
                if (!meaning) continue;
                const text = textOf(sheetNow.rows[item.row]!.cells[at]);
                if (!text && !['type', 'name', 'label'].includes(meaning.key)) continue;
                page.session.problems = [
                    { problem, spot: { id: item.id, key: meaning.key, language: meaning.language } },
                ];
                if (meaning.language && meaning.language !== page.editor.language) continue;
                await settle();
                const shown = page.text().split(problemText(problem)).length - 1;
                expect(shown, `${item.name}: ${meaning.key} ${meaning.language}`).toBe(1);
            }
            expect(page.wrong, item.name).toEqual([]);
        }
    });
});
