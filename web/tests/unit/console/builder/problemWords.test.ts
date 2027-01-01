// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { beforeEach, expect, test } from 'vitest';
import { createApp, h, nextTick } from 'vue';
import { useCode } from '@/console/areas/builder/choices/code';
import { checkForm } from '@/console/areas/builder/checks';
import { createEditor, type Editor, editorKey } from '@/console/areas/builder/editor';
import { listsOf } from '@/console/areas/builder/model/choices';
import { placeOfWritten } from '@/console/areas/builder/model/entities';
import type { FormulaProblem } from '@/console/areas/builder/model/formulas';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { located } from '@/console/areas/builder/model/problems';
import ProblemList from '@/console/areas/builder/ProblemList.vue';
import {
    findings,
    isAboutLanguages,
    isShown,
    placeName,
    problemOf,
    sentenceOf,
    someOf,
    wordsOf,
} from '@/console/areas/builder/problemWords';
import { unsaid } from '@/console/areas/builder/question/opened';
import { type Session, sessionKey } from '@/console/areas/builder/session';
import { c, s } from '@/console/areas/builder/words';
import { draftWords, f } from '@/console/areas/forms/words';
import type { Place, Problem } from '@/converter/types';
import { common, setLocale } from '@/lib/i18n';
import { snack } from '@/ui/snackbar';
import converterBn from '../../../../../strings/converter.bn.json';
import converterEn from '../../../../../strings/converter.en.json';
import ownBn from '../../../../../strings/builder_saving.bn.json';
import ownEn from '../../../../../strings/builder_saving.en.json';
import { book, column, sheet } from './forms';

// Mistakes of the converter in the words of the page: it speaks of questions and their settings, not of cells.

beforeEach(async () => {
    await setLocale('en');
    await Promise.all([common, c, f, s, draftWords].map((words) => words.load()));
});

const placeholders = (...texts: (string | undefined)[]) =>
    new Set(texts.flatMap((text = '') => [...text.matchAll(/\{(\w+)[,}]/g)].map(([, name]) => name!)));

/** What the page finds itself, and what it tells about it. */
const OWN: Record<string, string[]> = {
    file_not_saved: ['file', 'why'],
    translation_missing_unnamed: ['count'],
    translation_column_missing_unnamed: [],
};

test('Every sentence of this page is about a problem that the converter knows, with what it tells about it', () => {
    const languages = [
        [ownEn, converterEn],
        [ownBn, converterBn],
    ] as unknown as [Record<string, string>, Record<string, string>][];
    for (const [own, converter] of languages) {
        const keys = Object.keys(own).filter((key) => /^(what|fix)_/.test(key));
        expect(keys.length).toBeGreaterThan(50);
        for (const key of keys) {
            const code = key.replace(/^(what|fix)_/, '');
            if (!OWN[code]) expect(converter, key).toHaveProperty(`problem_${code}`);
            const known = placeholders(converter[`problem_${code}`], converter[`problem_${code}_fix`]);
            const told = new Set([...known, ...(OWN[code] ?? [])]);
            expect([...placeholders(own[key])].filter((name) => !told.has(name))).toEqual([]);
        }
    }
});

const problem = (code: string, args = {}, at?: Place, also?: Place[]): Problem => ({
    code,
    severity: 'error',
    args,
    ...(at && { at }),
    ...(also && { also }),
});

test('What is wrong and what to do, also for problems without words of their own', async () => {
    expect(wordsOf(problem('choice_list_unknown', { list: 'yn' }))).toEqual({
        text: 'The list “yn” has no choices yet.',
        fix: 'Write the first choice, or use the choices of another list.',
    });
    const other = wordsOf(problem('reference_unknown', { name: 'ownr' }));
    expect(other.text).toContain('“ownr”');
    expect(other.text).not.toMatch(/reference_unknown/);
    // Wording without a language has a name of its own here, not the converter's.
    const bare = { language: 'default', column: 'label', count: 2 };
    expect(wordsOf(problem('translation_missing', bare))).toEqual({
        text: '2 texts are missing in the wording without a language.',
        fix: 'Write them under “Languages”. A missing text is shown as “-”.',
    });
    expect(wordsOf(problem('translation_column_missing', bare)).text).not.toContain('default');
    // A newer converter: never an empty line.
    expect(wordsOf(problem('from_the_future')).text).not.toBe('');
    await setLocale('bn');
    expect(wordsOf(problem('choice_list_unknown', { list: 'yn' })).text).toBe(
        '“yn” তালিকায় এখনো কোনো বিকল্প নেই।',
    );
});

test('A mistake in a formula says what to write instead', async () => {
    const said = (code: FormulaProblem['code'], more = {}) =>
        sentenceOf(problemOf({ code, name: 'sum', example: 'sum(${amount})', ...more }));
    expect(said('answers_calculated')).toBe(
        'sum() takes answers only as they are. With something worked out between its brackets, the form does not ' +
            'open on a phone. Work that out in a calculation of its own, inside the repeat if there is one, and use ' +
            'its name here, for example sum(${amount}).',
    );
    // Phones let people begin such a repeat.
    expect(said('never_begins')).toContain('in the browser the repeat never begins');
    for (const locale of ['en', 'bn'] as const) {
        await setLocale(locale);
        for (const code of [
            'other_repeat',
            'brackets_in_repeat',
            'brackets_two_answers',
            'brackets_with_itself',
            'answers_compared',
            'not_in_repeat',
            'selected_number',
            'selected_number_answer',
            'never_begins',
        ] as const) {
            expect(said(code)).toContain('sum(${amount})');
            expect(said(code)).not.toContain('problem_');
        }
        const other = '${item}[g/name = current()/../g/name]';
        const unclear = said('brackets_with_itself_unclear', { example: undefined, other });
        expect(unclear).toContain(other);
        // Behind a repeat they lead to the wrong answers.
        expect(unclear).toMatch(/“\.”.*“\.\.\/”/);
        expect(unclear).not.toContain('sum(${amount})');
    }
});

test('A shared list that would get no row is put right in its field', () => {
    const form = book(
        sheet('survey', 'type | name | label | save_to', [
            ['begin_repeat', 'house', 'House'],
            ['text', 'head', 'Who is the head?', 'head'],
            ['begin_repeat', 'member', 'Member'],
            ['integer', 'age', 'Age'],
            ['end_repeat'],
            ['end_repeat'],
        ]),
        sheet('entities', 'list_name | label | create_if', [['houses', '${head}', '${age} > 3']]),
    );
    // As the converter says it, see the sample form "entity_inner_repeat".
    const args = {
        list: 'houses',
        column: 'create_if',
        name: 'age',
        repeat: 'member',
        example: 'sum(${age})',
    };
    const at = { sheet: 'entities', row: 2, column: 'create_if', cell: 'C2' };
    const said = problem('entity_inner_repeat', args, at);
    const found = [...located(form, [said])];
    expect(found[0]!.spot).toMatchObject({ role: 'entities', key: 'create_if' });
    expect(placeName(form, found[0]!.spot, at, null, () => undefined as never)).toBe(s('place_lists'));
    const place = placeOfWritten(form, 'houses');
    expect(sentenceOf(found[0]!.problem)).toContain('for example sum(${age})');
    // Only the converter knows whether the row finds a place, so it is said beside what the field finds by itself.
    expect(unsaid(found, '${age} > 3', form, place, 'create_if')).toEqual(found);
    expect(checkForm(form, [said])).toEqual([]);
});

test('What is asked inside a group decides neither about showing it nor about how often it comes', async () => {
    await setLocale('bn');
    const { text } = wordsOf(problemOf({ code: 'inside', name: 'n' }));
    expect(text).toContain('দেখানো হবে কি না');
    expect(text).toContain('কতবার আসবে');
});

const wells = book(
    sheet('survey', 'type | name | label::Bangla (bn) | label::English (en) | relevant | office_note', [
        ['text', 'owner', 'মালিকের নাম', 'Owner'],
        ['begin group', 'more', 'আরও', 'More'],
        ['integer', 'depth', 'কত গভীর?', null, '${ownr} = 1'],
        ['end group'],
        ['calculate', 'total'],
        [null, null, null, null, null, 'ask the office'],
    ]),
    sheet('choices', 'list_name | name | label::Bangla (bn)', [
        ['yn', 'yes', 'হ্যাঁ'],
        ['yn', 'yes'],
        ['other', null],
        [null, 'two', 'দুই'],
        [null, 'three'],
    ]),
    sheet('settings', 'form_title | default_language', [['Wells', 'Hindi (hi)']]),
    sheet('entities', 'list_name | label', [['wells', '${owner}']]),
    sheet('other', 'whatever', [['x']], { name: 'Notes' }),
);

function placesOf(...all: Place[]) {
    const [one] = findings(located(wells, [problem('any', {}, all[0], all.slice(1))]));
    return one!.spots.map((spot, i) => ({
        spot,
        name: placeName(wells, spot, all[i], 'English (en)', (id) => outlineOf(wells).byId.get(id)),
    }));
}

test('A place has the name that people see', () => {
    const [label, relevant, end, total, extra] = placesOf(
        { sheet: 'survey', row: 4, column: 'label::Bangla (bn)', cell: 'C4' },
        { sheet: 'survey', row: 4, column: 'relevant', cell: 'E4' },
        { sheet: 'survey', row: 5 },
        { sheet: 'survey', row: 6, column: 'calculation' },
        { sheet: 'survey', row: 2, column: 'office_note', cell: 'F2' },
    );
    // Without a wording in the language shown it is the one in another language.
    expect(label!.name).toBe('কত গভীর?, Wording in Bangla (bn)');
    expect(relevant!.name).toBe('কত গভীর?, Show only if');
    expect(end!.name).toBe('More');
    expect(total!.name).toBe('total, Work out by itself');
    expect(extra!.name).toBe('Owner');
    for (const { spot } of [label!, relevant!, end!, total!, extra!]) expect(isShown(spot)).toBe(true);
});

test('Choices go by their wording or their number, settings and lists by their part of the page', () => {
    const [yes, second, none, list, main, shared, notes, nowhere] = placesOf(
        { sheet: 'choices', row: 2, column: 'name' },
        { sheet: 'choices', row: 3, column: 'name' },
        { sheet: 'choices', row: 4, column: 'label::Bangla (bn)' },
        { sheet: 'choices', column: 'label::Bangla (bn)' },
        { sheet: 'settings', row: 2, column: 'default_language' },
        { sheet: 'entities', row: 2, column: 'label' },
        { sheet: 'Notes', row: 2 },
        { sheet: 'gone', row: 2 },
    );
    expect(yes!.name).toBe('Choice “হ্যাঁ” of the list yn, Code');
    expect(second!.name).toBe('Choice 2 of the list yn, Code');
    expect(none!.name).toBe('Choice 1 of the list other, Wording in Bangla (bn)');
    expect(list!.name).toBe('Languages, Wording in Bangla (bn)');
    expect(main!.name).toBe('Languages, Main language');
    expect(shared!.name).toBe('What the form writes into shared lists');
    expect(notes!.name).toBe('Sheet “Notes” of the spreadsheet');
    expect(isAboutLanguages(list!.spot) && isAboutLanguages(main!.spot)).toBe(true);
    expect(isAboutLanguages(yes!.spot) || isAboutLanguages(shared!.spot)).toBe(false);
    // There is nothing on this page to lead to.
    expect(isShown(notes!.spot) || isShown(nowhere!.spot)).toBe(false);
});

test('A choice that belongs to no list leads nowhere', () => {
    const places = placesOf(
        { sheet: 'choices', row: 5, column: 'list_name' },
        { sheet: 'choices', row: 6, column: 'list_name' },
    );
    expect(places.map((x) => x.name)).toEqual([
        'Choice “দুই”, which belongs to no list',
        'Choice “three”, which belongs to no list',
    ]);
    expect(places.some((x) => isShown(x.spot))).toBe(false);
});

test('Only what has languages leads to them, and a missing language is the one that is named', () => {
    const [own, code, rule, row] = placesOf(
        { sheet: 'survey', column: 'office_note' },
        { sheet: 'choices', column: 'note to self' },
        { sheet: 'survey', column: 'relevant' },
        { sheet: 'survey', row: 7 },
    );
    expect(own!.name).toBe('Column “office_note” of the sheet “survey”');
    expect(code!.name).toBe('Column “note to self” of the sheet “choices”');
    expect(rule!.name).toBe('Column “relevant” of the sheet “survey”, Show only if');
    expect(row!.name).toBe('Row 7 of the sheet “survey”');
    for (const { spot } of [own!, code!, rule!, row!])
        expect(isAboutLanguages(spot) || isShown(spot)).toBe(false);

    const at = { sheet: 'choices', column: 'label::Bangla (bn)' };
    const missing = problem('translation_column_missing', { language: 'English (en)', column: 'label' }, at);
    const [found] = located(wells, [missing]);
    expect(placeName(wells, found!.spot, at, null, () => undefined)).toBe(
        'Languages, Wording in English (en)',
    );
});

/** A piece of the page with an editor around it. Warnings of Vue end the test. */
function mount(editor: Editor, session: object, piece: () => unknown) {
    const root = document.createElement('div');
    const app = createApp({ setup: () => piece() });
    app.config.warnHandler = (warning) => {
        throw new Error(warning);
    };
    app.provide(editorKey, editor);
    app.provide(sessionKey, session as Session);
    app.mount(root);
    return root;
}

test('A row that is no question can be deleted where it is listed', async () => {
    const editor = createEditor(wells);
    const skipped = { ...problem('row_skipped', {}, { sheet: 'survey', row: 7 }), severity: 'hint' as const };
    // Two of a kind about the same place are two entries.
    const at = { sheet: 'survey', row: 4, column: 'relevant', cell: 'E4' };
    const gone = ['a', 'b'].map((choice) => problem('choice_gone', { name: 'owner', choice }, at));
    const session = { problems: located(wells, [skipped, ...gone]) };
    const root = mount(editor, session, () => () => h(ProblemList));
    expect(root.querySelectorAll('li')).toHaveLength(3);
    expect(root.textContent).toContain('Row 7 of the sheet “survey”');
    [...root.querySelectorAll('button')].find((x) => x.textContent!.includes('Delete the row'))!.click();
    await nextTick();
    expect(column(editor.book, 'office_note')).not.toContain('ask the office');
    expect(root.textContent).not.toContain('Row 7 of the sheet');
    snack.value!.action!.run();
    expect(editor.book).toEqual(wells);
});

test('A file that is missing can be chosen in the list, whatever its own name is', async () => {
    const at = { sheet: 'choices', row: 2, column: 'audio' };
    const missing = problem('media_file_missing', { file: 'yes.mp3' }, at);
    const added: File[] = [];
    const session = {
        problems: located(wells, [missing]),
        addFiles: (files: File[]) => added.push(...files),
    };
    const root = mount(createEditor(wells), session, () => () => h(ProblemList));
    const input = root.querySelector('input')!;
    let asked = 0;
    input.click = () => void asked++;
    [...root.querySelectorAll('button')].find((x) => x.textContent!.includes('Choose the file'))!.click();
    expect([asked, input.accept]).toEqual([1, '.mp3']);
    Object.defineProperty(input, 'files', { value: [new File(['yes'], 'recording 7.mp3')] });
    input.dispatchEvent(new Event('change'));
    expect(added.map((x) => x.name)).toEqual(['yes.mp3']);
    expect(await added[0]!.text()).toBe('yes');
});

test('A formula that does not follow a changed code is named', () => {
    const editor = createEditor(
        book(
            sheet('survey', 'type | name | label | relevant', [
                ['select_one yn', 'sick', 'Is anybody sick?'],
                ['text', 'who', 'Who?', "concat(${sick}, '') = 'yes'"],
                ['text', 'when', 'When?', "${sick} = 'yes'"],
            ]),
            sheet('choices', 'list_name | name', [['yn', 'yes']]),
        ),
    );
    const { id } = listsOf(editor.book).get('yn')!.choices[0]!;
    let code!: ReturnType<typeof useCode>;
    mount(editor, {}, () => ((code = useCode(() => id)), () => null));
    code.text.value = 'ja';
    code.take();
    expect(column(editor.book, 'relevant')).toEqual(['', "concat(${sick}, '') = 'yes'", "${sick} = 'ja'"]);
    expect(snack.value!.text).toBe(
        'The code “yes” is changed. Check these formulas, because they may now give a different result: “Who?, Show only if”',
    );
});

test('Of many names the first are written out', async () => {
    const names = [...'abcdefgh'];
    expect(someOf(['a', 'b'])).toBe('“a” and “b”');
    expect(someOf(names.slice(0, 6))).toContain('“f”');
    expect(someOf(names)).toMatch(/“e” and 3 more$/);
    expect(someOf(['ক'.repeat(80)])).toBe(`“${'ক'.repeat(59)}…”`);
    await setLocale('bn');
    expect(someOf(names)).toMatch(/আরও ৩টি$/);
});
