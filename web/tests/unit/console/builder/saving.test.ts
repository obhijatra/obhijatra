// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { createApp, type EffectScope, effectScope, watch } from 'vue';
import { createEditor, editorKey } from '@/console/areas/builder/editor';
import { withValue } from '@/console/areas/builder/model/sheets';
import { wordsOf } from '@/console/areas/builder/problemWords';
import SaveState from '@/console/areas/builder/SaveState.vue';
import { createSession, openBuilding } from '@/console/areas/builder/saving';
import { sessionKey } from '@/console/areas/builder/session';
import { s } from '@/console/areas/builder/words';
import type { Brought, Known } from '@/console/areas/forms/bring';
import { grouped } from '@/console/areas/forms/notes';
import { kept } from '@/console/areas/forms/save';
import { converted, f } from '@/console/areas/forms/words';
import type { Problem, Workbook } from '@/converter/types';
import { returns } from '@/lib/api/connection';
import type { FormOut } from '@/lib/api/types.gen';
import { common, setLocale } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { composed } from '@/lib/search';
import { snack } from '@/ui/snackbar';
import examples from '../../../../../contracts/vectors/spelling.json';
import { book, sheet } from './forms';
import { pretend, refusal, respelt } from './pretended';

// The form on screen is checked and saved while somebody works on it. The converter and the server are pretended,
// so that they can be slow, refuse, lose an answer, or have heard from somebody else.

const tool = {
    delay: 100,
    running: 0,
    most: 0,
    seen: [] as Workbook[],
    files: [] as string[],
    /** The files that the form names. */
    needs: [] as string[],
    itemsets: null as string | null,
    broken: false,
};
const labelOf = (form: Workbook) => String(form.sheets[0]!.rows[0]!.cells[2]);
vi.mock('@/console/areas/forms/bring', async (original) => ({
    ...(await original<object>()),
    async make(form: Workbook, { versions }: Known, files: string[] = []): Promise<Brought> {
        tool.most = Math.max(tool.most, ++tool.running);
        tool.seen.push(form);
        tool.files = files;
        await new Promise((r) => setTimeout(r, tool.delay));
        tool.running--;
        if (tool.broken)
            throw Object.assign(new Error('load'), { name: 'ConverterLoadError', code: 'fetch' });
        const wrong = labelOf(form).includes('${');
        const problem = (code: string, severity: Problem['severity'], args = {}): Problem => ({
            code,
            severity,
            args,
            at: { sheet: 'survey', row: 2, column: 'label' },
        });
        return {
            xform: wrong
                ? null
                : `form: ${labelOf(form)}${versions.length > 1 ? ` (${versions.length})` : ''}`,
            source: null,
            workbook: form,
            itemsets: tool.itemsets,
            errors: wrong ? [problem('reference_unknown', 'error')] : [],
            notes: [
                problem('label_missing', 'warning'),
                ...files.map((file) => problem('media_file_unused', 'warning', { file })),
                ...tool.needs
                    .filter((file) => !files.includes(file))
                    .map((file) => problem('media_file_missing', 'warning', { file })),
            ],
            formId: 'wells',
        };
    },
    spreadsheetOf: async (form: Workbook) => new Blob([`xlsx: ${labelOf(form)}`]),
}));

vi.mock('@/console/session', async (original) => ({
    ...(await original<object>()),
    me: { value: { id: 'me' } },
}));

const wells = book(
    sheet('survey', 'type | name | label', [
        ['text', 'owner', 'Owner'],
        ['integer', 'depth', 'Depth'],
    ]),
    sheet('settings', 'form_title | form_id', [['Wells', 'wells']]),
);
const says = (form: Workbook, label: string, row = 0): Workbook =>
    withValue(form, 'survey', row, 'label', label);

const context = {
    form: { id: 'f', project: 'p', xml_form_id: 'wells', name: 'Wells' } as FormOut,
};
let scope: EffectScope;

beforeEach(async () => {
    await setLocale('en');
    await Promise.all([common.load(), converted.load(), errors.load(), f.load(), s.load()]);
    vi.useFakeTimers({ now: new Date('2026-12-27T08:00:00Z') });
    Object.assign(tool, { delay: 100, running: 0, most: 0, seen: [], files: [] });
    Object.assign(tool, { needs: [], itemsets: null, broken: false });
    scope = effectScope();
});
afterEach(() => {
    scope.stop();
    vi.useRealTimers();
    vi.unstubAllGlobals();
});

const wait = (ms = 0) => vi.advanceTimersByTimeAsync(ms);

async function open(server = pretend(wells)) {
    vi.stubGlobal('fetch', server.fetch);
    // Whoever saved it last did so earlier.
    await wait(60_000);
    const opened = await openBuilding(context);
    const editor = createEditor(opened.book!);
    const session = scope.run(() => createSession(context, editor, opened))!;
    await wait(500);
    const type = (label: string, row = 0) => editor.change((form) => says(form, label, row));
    return { server, editor, session, type };
}

test('An opened form is checked and not saved again', async () => {
    const { server, session } = await open();
    expect(tool.seen).toHaveLength(1);
    expect(session.checking).toBe(false);
    expect(session.xform).toBe('form: Owner');
    expect(session.problems.map((x) => x.problem.code)).toEqual(['label_missing']);
    await wait(120_000);
    expect(server.saves).toHaveLength(0);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
});

test('It is known what stands in records: every question, and the codes of its choices', async () => {
    const fields = [
        { path: '/data/start', meta: true },
        { path: '/data/stock/cow/cow_n' },
        { path: '/data/crop', choices: [{ value: 'rice' }, { value: 'jute' }] },
    ];
    const schema = { fields } as never;
    const { session } = await open(pretend(wells, { schema }));
    expect([...session.published.names]).toEqual(['cow_n', 'crop']);
    // Of a matrix only the names of its questions tell which codes are in use.
    expect(session.published.codes).toEqual(
        new Map([
            ['cow_n', new Set()],
            ['crop', new Set(['rice', 'jute'])],
        ]),
    );
});

test('A change is looked at after one second and saved after three, with the XForm made of it', async () => {
    const { server, session, type } = await open();
    type('Name of the owner');
    expect(session).toMatchObject({ saving: 'waiting', dirty: true, checking: true });
    await wait(900);
    expect(tool.seen).toHaveLength(1);
    await wait(300);
    expect(tool.seen).toHaveLength(2);
    expect(session.checking).toBe(false);
    expect(server.saves).toHaveLength(0);
    await wait(2000);
    expect(server.saves).toHaveLength(1);
    expect(labelOf(server.book)).toBe('Name of the owner');
    expect(server.text(server.saves[0]!.xform)).toBe('form: Name of the owner');
    expect(server.saves[0]!.unfinished).toBe(false);
    expect(server.saves[0]!.source).toBeUndefined();
    expect(session).toMatchObject({ saving: 'saved', dirty: false, savedAt: server.draft!.at });
});

test('Somebody who types without a pause is saved now and then as well', async () => {
    const { server, type } = await open();
    for (let i = 0; i < 100; i++) {
        type(`Owner ${i}`);
        await wait(500);
    }
    expect(server.saves.length).toBeGreaterThanOrEqual(2);
    expect(server.saves.length).toBeLessThanOrEqual(4);
    await wait(4000);
    expect(labelOf(server.book)).toBe('Owner 99');
});

test('The converter never works on two states at a time, and leaves out those in between', async () => {
    const { server, session, type } = await open();
    tool.delay = 5000;
    type('One');
    await wait(1500);
    for (const label of ['Two', 'Three', 'Four']) {
        type(label);
        await wait(500);
    }
    await wait(20_000);
    expect(tool.most).toBe(1);
    expect(tool.seen.map(labelOf)).toEqual(['Owner', 'One', 'Four']);
    expect(labelOf(server.book)).toBe('Four');
    expect(server.text(server.saves.at(-1)!.xform)).toBe('form: Four');
    expect(session).toMatchObject({ saving: 'saved', checking: false });
});

test('A change while the form is being saved goes with the next save, and only one is on its way', async () => {
    const { server, session, type } = await open();
    let onTheirWay = 0;
    let most = 0;
    for (let i = 0; i < 3; i++)
        server.next(async (go) => {
            most = Math.max(most, ++onTheirWay);
            await new Promise((r) => setTimeout(r, 8000));
            onTheirWay--;
            return go();
        });
    type('One');
    await wait(4000);
    expect(session.saving).toBe('saving');
    type('Two');
    type('Deep', 1);
    expect(session.dirty).toBe(true);
    await wait(7500);
    expect(server.saves).toHaveLength(1);
    expect(session.saving).not.toBe('saved');
    await wait(20_000);
    expect(most).toBe(1);
    expect(server.saves.map((x) => labelOf(JSON.parse(server.text(x.workbook)!)))).toEqual(['One', 'Two']);
    // The second save knows the first.
    expect(server.book.sheets[0]!.rows[1]!.cells[2]).toBe('Deep');
    expect(session).toMatchObject({ saving: 'saved', dirty: false, theirs: null });
});

test('A save whose answer got lost is recognised, and nobody else is blamed', async () => {
    const { server, session, type } = await open();
    server.loseAnswer();
    type('One');
    await wait(3500);
    expect(session.saving).toBe('offline');
    expect(session.dirty).toBe(true);
    type('Two');
    await wait(3500);
    expect(server.saves).toHaveLength(2);
    expect(labelOf(server.book)).toBe('Two');
    expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
});

test('Also when several answers in a row got lost, and the first change was undone', async () => {
    const { server, editor, session, type } = await open();
    server.loseAnswer();
    type('One');
    await wait(3500);
    server.loseRequest();
    editor.undo();
    await wait(3500);
    // The server has "One" and the screen the state before it, so this is not saved yet.
    expect(session.dirty).toBe(true);
    returns.value++;
    await wait(1000);
    expect(labelOf(server.book)).toBe('Owner');
    expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
});

test('Without a connection it waits, and goes on when the server answers again', async () => {
    const { server, session, type } = await open();
    server.loseRequest('POST /api/v1/projects/p/uploads');
    type('One');
    await wait(3500);
    expect(session.saving).toBe('offline');
    expect(session.refusal).not.toBe('');
    returns.value++;
    await wait(100);
    expect(session.saving).toBe('saved');
    expect(labelOf(server.book)).toBe('One');
});

test('An answer that breaks off is a lost one', async () => {
    const { server, session, type } = await open();
    server.next(async (go) => {
        await go();
        return new Response('{"draft": {');
    });
    type('One');
    await wait(3500);
    expect(session.saving).toBe('offline');
    await wait(31_000);
    expect(session).toMatchObject({ saving: 'saved', theirs: null });
});

test('A server in trouble is asked again after half a minute', async () => {
    const { server, session, type } = await open();
    server.refuse(503, 'busy');
    type('One');
    await wait(3500);
    expect(session.saving).toBe('offline');
    await wait(31_000);
    expect(session.saving).toBe('saved');
    expect(server.saves).toHaveLength(1);
});

test('A refusal says why, is not repeated by itself, and ends with the next change', async () => {
    const { server, session, type } = await open();
    server.refuse(409, 'form_id_fixed');
    server.refuse(409, 'form_id_fixed');
    type('One');
    await wait(3500);
    expect(session.saving).toBe('refused');
    expect(session.refusal).not.toBe('');
    expect(session.dirty).toBe(true);
    await wait(120_000);
    expect(server.saves).toHaveLength(0);
    expect(await session.save()).toBe(false);
    expect(session.saving).toBe('refused');
    type('Two');
    await wait(3500);
    expect(session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
    expect(labelOf(server.book)).toBe('Two');
});

test('What the server has cleaned up is sent once more', async () => {
    const { server, session, type } = await open();
    type('One');
    await wait(3500);
    // The label of the second question does not come into this form, so its XForm is the same as before.
    type('Deep', 1);
    server.refuse(422, 'invalid', { xform: 'upload_missing' });
    await wait(3500);
    expect(session.saving).toBe('saved');
    expect(server.uploads.filter((x) => x === 'form: One')).toHaveLength(2);
    expect(server.saves).toHaveLength(2);
});

test('What the converter lets pass keeps a form from being published as well, with the name of the question', async () => {
    const { server, session, editor } = await open();
    const put = (text: string) =>
        editor.change((form) => withValue(form, 'survey', 1, 'constraint', text), 'constraint');
    put('. / 2 > 5');
    await wait(3500);
    expect(session.problems.map(({ problem, spot }) => [problem.code, spot.key])).toEqual([
        ['expression_operator', 'constraint'],
        ['label_missing', 'label'],
    ]);
    // What people try out and what devices would get is the form before that.
    expect(session.xform).toBe('form: Owner');
    expect(server.draft).toMatchObject({ unfinished: true });
    const [saved] = grouped(kept(server.saves[0]!.converter));
    expect(saved).toMatchObject({
        group: 'error',
        lines: [{ text: '“/” does not work in these formulas.' }],
    });
    expect(saved!.lines[0]!.place).toBe('“Depth”: Sheet survey, row 3, column constraint (cell D3)');

    // It works, but hardly as it is meant.
    put("${later} = 'x'");
    editor.change((form) => ({
        ...form,
        sheets: form.sheets.map((its) =>
            its.role === 'survey'
                ? { ...its, rows: [...its.rows, { cells: ['text', 'later', 'Later'] }] }
                : its,
        ),
    }));
    await wait(3500);
    expect(session.problems.map(({ problem }) => problem.code)).toEqual(['label_missing', 'later']);
    expect(server.draft).toMatchObject({ unfinished: false });
});

test('A form with mistakes is saved with the last form without them, and marked', async () => {
    const { server, session, type } = await open();
    type('Good');
    await wait(3500);
    type('Hello ${nobody}');
    await wait(3500);
    expect(server.saves).toHaveLength(2);
    expect(server.saves[1]!).toMatchObject({ unfinished: true, xform: server.saves[0]!.xform });
    expect(labelOf(server.book)).toBe('Hello ${nobody}');
    expect(server.saves[1]!.converter!.warnings![0]).toContain('reference_unknown');
    expect(session.problems[0]).toMatchObject({ problem: { severity: 'error' }, spot: { key: 'label' } });
    // Trying the form out goes on with the last good state.
    expect(session.xform).toBe('form: Good');
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    type('Hello');
    await wait(3500);
    expect(server.draft).toMatchObject({ unfinished: false });
    expect(server.text(server.draft!.xform)).toBe('form: Hello');
});

test('A draft that was unfinished when it was opened keeps the XForm that the server has', async () => {
    const server = pretend(says(wells, 'Hello ${nobody}'), { unfinished: true });
    const { session, type } = await open(server);
    const { xform } = server.draft!;
    expect(session).toMatchObject({ saving: 'saved', dirty: false, xform: null });
    type('Hello ${somebody}');
    await wait(3500);
    expect(server.draft).toMatchObject({ unfinished: true, xform });
    expect(labelOf(server.book)).toBe('Hello ${somebody}');
});

test('An unfinished draft that turns out to be right is saved as finished', async () => {
    const { server, session } = await open(pretend(wells, { unfinished: true }));
    await wait(1000);
    expect(server.draft!.unfinished).toBe(false);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
});

test('When the converter cannot start, the work is saved all the same, and checked when there is a connection', async () => {
    tool.broken = true;
    const { server, session, type } = await open();
    expect(session.unchecked).not.toBe('');
    type('One');
    await wait(3500);
    expect(labelOf(server.book)).toBe('One');
    expect(server.draft!.unfinished).toBe(true);
    expect(session.xform).toBeNull();
    tool.broken = false;
    returns.value++;
    await wait(1000);
    expect(session.unchecked).toBe('');
    expect(server.draft!.unfinished).toBe(false);
    expect(server.text(server.draft!.xform)).toBe('form: One');
});

test('While the converter is still on its way, the work is saved without it', async () => {
    tool.delay = 300_000;
    const { server, session, type } = await open();
    const { xform } = server.draft!;
    type('One');
    await wait(14_000);
    expect(labelOf(server.book)).toBe('One');
    expect(server.draft).toMatchObject({ unfinished: true, xform });
    expect(session).toMatchObject({ saving: 'saved', dirty: false, checking: true, unchecked: '' });
    type('Two');
    await wait(14_000);
    expect(labelOf(server.book)).toBe('Two');
    expect(server.saves).toHaveLength(2);
    // It is there at last, and goes over the newest state.
    tool.delay = 100;
    await wait(300_000);
    expect(server.draft!.unfinished).toBe(false);
    expect(server.text(server.draft!.xform)).toBe('form: Two');
    expect(session).toMatchObject({ saving: 'saved', dirty: false, checking: false });
});

test('Undoing back to what the server has saves nothing', async () => {
    const { server, editor, session, type } = await open();
    type('One');
    await wait(500);
    editor.undo();
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    await wait(60_000);
    expect(server.saves).toHaveLength(0);
});

test('Saving at once waits for the converter and says whether the server has it', async () => {
    const { server, session, type } = await open();
    tool.delay = 3000;
    type('One');
    const saved = session.save();
    await wait(1000);
    type('Two');
    await wait(8000);
    expect(await saved).toBe(true);
    expect(labelOf(server.book)).toBe('Two');
    server.loseRequest('POST');
    type('Three');
    const lost = session.save();
    await wait(4000);
    expect(await lost).toBe(false);
});

test('Somebody else has saved: nothing is overwritten, and it says who and what', async () => {
    const { server, session, type } = await open();
    server.otherSaves(says(says(wells, 'Their owner'), 'Their depth', 1));
    type('My owner');
    await wait(3500);
    expect(session.saving).toBe('conflict');
    expect(session.theirs).toMatchObject({
        person: { id: 'other', name: 'Karim' },
        what: 'saved',
        at: server.draft!.at,
    });
    expect(session.theirs!.changed!.changed).toEqual(['Their owner', 'Their depth']);
    expect(session.theirs!.mine.changed).toEqual(['My owner']);
    // It waits for the person, whatever they do meanwhile.
    type('My second try');
    expect(session.theirs!.mine.changed).toEqual(['My second try']);
    returns.value++;
    await wait(120_000);
    expect(await session.save()).toBe(false);
    expect(session.dirty).toBe(true);
    expect(server.saves).toHaveLength(0);
    expect(labelOf(server.book)).toBe('Their owner');
});

test("Somebody else has saved, and here nothing is one's own: their form is on screen, without a question", async () => {
    // The converter goes over an unfinished draft by itself, and only that is saved.
    tool.delay = 1500;
    const server = pretend(wells, { unfinished: true });
    const { editor, session } = await open(server);
    server.otherSaves(says(wells, 'Theirs'));
    await wait(5000);
    expect(session).toMatchObject({ theirs: null, deciding: false, dirty: false, saving: 'saved' });
    expect(labelOf(editor.book)).toBe('Theirs');
    expect(snack.value?.text).toBe('Karim has changed this form. You see the newest state.');
    expect(session.xform).toBe('form: Theirs');
    expect(server.saves).toHaveLength(0);
    // From here on it is theirs that is compared.
    editor.change((form) => says(form, 'Both'));
    await wait(3500);
    expect(labelOf(server.book)).toBe('Both');
});

test('Whoever publishes at once waits until the converter has seen the form', async () => {
    tool.delay = 5000;
    const { server, session } = await open(pretend(wells, { unfinished: true }));
    expect(session).toMatchObject({ saving: 'saved', dirty: false, checking: true });
    const saved = session.save();
    await wait(6000);
    expect(await saved).toBe(true);
    expect(server.draft!.unfinished).toBe(false);
    // Nobody waits twice.
    const again = session.save();
    await wait();
    expect(await again).toBe(true);
    expect(tool.seen).toHaveLength(1);
});

test('Take theirs: their form is on screen, mine is gone, and saving goes on', async () => {
    const { server, editor, session, type } = await open();
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(3500);
    expect(await session.takeTheirs()).toBe(true);
    expect(labelOf(editor.book)).toBe('Theirs');
    expect(editor.canUndo).toBe(false);
    expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
    await wait(1000);
    expect(session.xform).toBe('form: Theirs');
    type('Both');
    await wait(3500);
    expect(labelOf(server.book)).toBe('Both');
    expect(session.saving).toBe('saved');
});

test('When they put a finished XForm in its place, it cannot be shown here', async () => {
    const { server, session, type } = await open();
    server.otherSaves(null);
    type('Mine');
    await wait(3500);
    expect(session.theirs!.changed).toBeNull();
    expect(await session.takeTheirs()).toBe(false);
    expect(session.dirty).toBe(false);
});

test('Keep mine as a copy: a new form with a title and an ID of its own, also after a lost answer', async () => {
    const { server, editor, session, type } = await open();
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine ${nobody}');
    await wait(3500);
    server.loseRequest('POST /api/v1/projects/p/forms');
    const first = session.keepAsCopy().catch((e: unknown) => e);
    await wait(1000);
    expect(await first).toMatchObject({ code: 'no_connection' });
    const copy = session.keepAsCopy();
    await wait(1000);
    expect(await copy).toMatchObject({ id: 'copy1' });
    const [{ name, draft }] = server.forms as [(typeof server.forms)[0]];
    const own = JSON.parse(server.text(draft.workbook)!) as Workbook;
    expect(name).toBe('Wells (copy)');
    expect(own.sheets[1]!.rows[0]!.cells).toEqual(['Wells (copy)', 'wells_2']);
    expect(own.sheets[0]).toEqual(editor.book.sheets[0]);
    // It has a mistake, so the devices' part is the empty form.
    expect(draft.unfinished).toBe(true);
    expect(server.text(draft.xform)).toMatch(/<h:title>Wells \(copy\)<.* id="wells_2" .*<h:body\/>/);
    expect(session.dirty).toBe(false);
    expect(labelOf(server.book)).toBe('Theirs');
});

test('Somebody else has published: the same draft goes on, another one is a conflict', async () => {
    const { server, session, type } = await open();
    type('One');
    await wait(3500);
    server.publish();
    type('Two');
    await wait(3500);
    expect(session).toMatchObject({ saving: 'saved', theirs: null });
    expect(labelOf(server.book)).toBe('Two');
    server.otherSaves(says(wells, 'Theirs'));
    server.publish();
    type('Three');
    await wait(3500);
    expect(session.theirs).toMatchObject({ what: 'published', person: { name: 'Karim' } });
    expect(server.draft).toBeNull();
});

test('After somebody else has published, the next draft gets a version of its own', async () => {
    const { server, session, type } = await open();
    type('One');
    await wait(3500);
    server.publish();
    type('Two');
    await wait(5000);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    expect(labelOf(server.book)).toBe('Two');
    expect(await server.blocks()).toEqual([]);
    // Whoever publishes at once waits for that as well.
    server.publish();
    type('Three');
    const saved = session.save();
    await wait(1000);
    expect(await saved).toBe(true);
    expect(labelOf(server.book)).toBe('Three');
    expect(await server.blocks()).toEqual([]);
});

test('A draft whose version is published already gets another one as soon as it is opened', async () => {
    const { server, type } = await open();
    type('One');
    await wait(3500);
    const { xform } = server.draft!;
    server.publish();
    server.otherSaves(says(wells, 'Two'), [], server.text(xform));
    expect(await server.blocks()).toEqual(['version_taken']);
    const { session } = await open(server);
    await wait(1000);
    expect(await server.blocks()).toEqual([]);
    expect(labelOf(server.book)).toBe('Two');
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
});

test('The version in use is the one that the form names, also when an older one has a later time', async () => {
    const { server, session, type } = await open();
    type('One');
    await wait(3500);
    server.publish();
    server.otherSaves(says(wells, 'From the future'));
    server.publish();
    server.all.clockWasAhead = true;
    const again = await open(server);
    expect(labelOf(again.editor.book)).toBe('One');
    again.type('Two');
    await wait(3500);
    expect(labelOf(server.book)).toBe('Two');
    expect(session.theirs).toBeNull();
});

test('A server that contradicts itself is not asked without end', async () => {
    const { server, session, type } = await open();
    for (let i = 0; i < 50; i++) server.refuse(409, 'draft_changed');
    server.asked.length = 0;
    type('One');
    await wait(3500);
    expect(session.saving).toBe('refused');
    expect(server.asked.length).toBeLessThan(40);
});

test('Names and codes of all published versions are known, not only those of the newest', async () => {
    const { server, session, type } = await open();
    const values = (...all: string[]) => all.map((value) => ({ value, label: {} }));
    server.all.fields = [
        { path: 'colour', choices: values('1', '2', '3') },
        { path: 'group/colour', choices: values('7') },
        { path: 'depth#' },
        { path: 'gone' },
    ];
    // One version alone is known from the start.
    await wait(60_000);
    expect(session.published.names).toEqual(new Set());
    type('One');
    await wait(3500);
    server.publish();
    const again = await open(server);
    expect(again.session.published.names).toEqual(new Set(['colour', 'depth', 'gone']));
    expect(again.session.published.codes.get('colour')).toEqual(new Set(['1', '2', '3', '7']));
    // Also after somebody has published meanwhile, and when the line was gone at that moment.
    again.type('Two');
    await wait(3500);
    server.publish();
    server.all.fields.push({ path: 'newer' });
    server.loseRequest('GET /api/v1/forms/f/submissions/fields');
    again.type('Three');
    await wait(5000);
    expect(again.session).toMatchObject({ saving: 'saved', theirs: null });
    returns.value++;
    await wait(100);
    expect(again.session.published.names.has('newer')).toBe(true);
    expect(again.session.published.names.has('gone')).toBe(true);
});

test('The first draft of a published form is refused when another version was published since', async () => {
    const { server, session, type } = await open(pretend(wells, { drafted: false }));
    expect(session.savedAt).toBe(0);
    server.otherSaves(says(wells, 'Theirs'));
    server.publish();
    type('Mine');
    await wait(3500);
    expect(session.theirs).toMatchObject({ what: 'published' });
    expect(server.saves).toHaveLength(0);
});

test('The first draft of a published form starts with the first change', async () => {
    const { server, session, type } = await open(pretend(wells, { drafted: false }));
    await wait(60_000);
    expect(server.draft).toBeNull();
    type('Mine');
    await wait(3500);
    expect(session.saving).toBe('saved');
    expect(labelOf(server.book)).toBe('Mine');
});

test('Somebody else threw the draft away', async () => {
    const { server, session, type } = await open();
    server.discard();
    type('Mine');
    await wait(3500);
    // The version in use is what the draft began with, so nothing of theirs is lost.
    expect(session).toMatchObject({ saving: 'saved', theirs: null });
    server.discard();
    type('Mine again');
    await wait(3500);
    expect(session.theirs).toMatchObject({ what: 'discarded', person: { name: '' }, at: 0 });
});

test('Files are saved with the form, once, and shown before and after', async () => {
    const { server, session } = await open();
    const urls = vi.spyOn(URL, 'createObjectURL');
    session.addFiles([new File(['picture'], 'well.png'), new File(['a,b'], 'depths.csv')]);
    expect(session.saving).toBe('waiting');
    const before = await session.addressOf('well.png');
    expect(before).toMatch(/^blob:/);
    expect(await session.addressOf('well.png')).toBe(before);
    expect(urls).toHaveBeenCalledTimes(1);
    expect(await session.addressOf('none.png')).toBeNull();
    await wait(3500);
    expect(tool.files).toEqual(['well.png', 'depths.csv']);
    expect(server.draft!.files.map((x) => x.name)).toEqual(['well.png', 'depths.csv']);
    expect(server.uploads.filter((x) => x === 'picture')).toHaveLength(1);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    session.useList('villages.csv', 'l1');
    session.removeFile('depths.csv');
    await wait(3500);
    expect(server.draft!.files).toEqual([
        { name: 'well.png', sha256: expect.stringMatching(/^sha/) },
        { name: 'villages.csv', list: 'l1' },
    ]);
    expect(server.uploads.filter((x) => x === 'picture')).toHaveLength(1);
});

test('Files whose save got no answer are recognised too, and files of somebody else are not', async () => {
    const { server, session, type } = await open();
    server.loseAnswer();
    session.addFiles([new File(['picture'], 'well.png')]);
    await wait(3500);
    expect(session.saving).toBe('offline');
    returns.value++;
    await wait(1000);
    expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
    server.otherSaves(server.book, [{ name: 'other.png', sha256: 'sha-0' }]);
    type('Mine');
    await wait(3500);
    expect(session.saving).toBe('conflict');
});

const UPLOAD = 'POST /api/v1/projects/p/uploads';
const PART = 'GET /api/v1/forms/f/versions';
const slowly = (ms: number) => async (go: () => Promise<Response>) => {
    await new Promise((r) => setTimeout(r, ms));
    return go();
};

test('A film on its way holds up no words, and is saved when it has arrived', async () => {
    const { server, session, type } = await open();
    server.next(async (go) => {
        await new Promise((r) => setTimeout(r, 600_000));
        return go();
    }, UPLOAD);
    session.addFiles([new File(['film'], 'well.mp4')]);
    type('One');
    await wait(3500);
    expect(labelOf(server.book)).toBe('One');
    // Not all of it is there yet, and nobody asks the server for nothing meanwhile.
    expect(session).toMatchObject({ saving: 'waiting', dirty: true });
    await wait(60_000);
    expect(server.saves).toHaveLength(1);
    type('Two');
    const saved = session.save();
    await wait(1000);
    expect(labelOf(server.book)).toBe('Two');
    expect(server.draft!.files).toEqual([]);
    await wait(600_000);
    expect(await saved).toBe(true);
    expect(server.draft!.files.map((x) => x.name)).toEqual(['well.mp4']);
    expect(server.uploads.filter((x) => x === 'film')).toHaveLength(1);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
});

test('A file that has arrived is not sent again while the form is refused', async () => {
    const { server, session, type } = await open();
    session.addFiles([new File(['film'], 'well.mp4')]);
    for (const label of ['One', 'Two', 'Three']) {
        server.refuse(409, 'form_id_taken');
        type(label);
        await wait(4000);
        expect(session.saving).toBe('refused');
    }
    // Unless the server has cleaned it up since then, and then once.
    server.refuse(422, 'invalid', { files: 'upload_missing' });
    server.refuse(422, 'invalid', { files: 'upload_missing' });
    type('Four');
    await wait(60_000);
    expect(server.uploads.filter((x) => x === 'film')).toHaveLength(2);
    expect(session.saving).toBe('refused');
    type('Five');
    await wait(4000);
    expect(server.draft!.files.map((x) => x.name)).toEqual(['well.mp4']);
    expect(session.saving).toBe('saved');
});

test('A file whose way breaks off again and again rests longer than it travels', async () => {
    const { server, session } = await open();
    let tries = 0;
    for (let i = 0; i < 100; i++)
        server.next(async () => {
            tries++;
            await new Promise((r) => setTimeout(r, 120_000));
            // The website notices at once that the server can still be reached.
            setTimeout(() => returns.value++, 4000);
            throw new TypeError('Failed to fetch');
        }, UPLOAD);
    session.addFiles([new File(['film'], 'well.mp4')]);
    await wait(125_000);
    expect(session.saving).toBe('offline');
    await wait(3_600_000 - 125_000);
    expect(tries).toBeGreaterThan(3);
    expect(tries).toBeLessThan(9);
    expect(server.saves).toHaveLength(0);
    // Somebody who presses the button waits no longer.
    const before = tries;
    await wait(200_000);
    void session.save();
    await wait(10);
    expect(tries).toBeGreaterThan(before);
});

/** A file that the browser cannot read, at all or the first `times` times. */
const unreadable = (name: string, times = Infinity): File => {
    const file = new File(['picture'], name);
    file.slice = (...of) => {
        if (times-- <= 0) return File.prototype.slice.call(file, ...of);
        const part = new Blob();
        part.arrayBuffer = async () => {
            throw new DOMException('It has changed since', 'NotReadableError');
        };
        return part;
    };
    return file;
};

test('A file that the browser cannot read any more is named, and everything else is saved', async () => {
    tool.needs = ['well.png', 'pump.png'];
    const { server, session, type } = await open();
    session.addFiles([unreadable('well.png'), new File(['pump'], 'pump.png')]);
    type('One');
    await wait(5000);
    expect(labelOf(server.book)).toBe('One');
    expect(server.draft!.files.map((x) => x.name)).toEqual(['pump.png']);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    expect(session.lost).toEqual([
        { name: 'well.png', why: expect.stringContaining('Choose it again'), stays: false },
    ]);
    const found = session.problems.map((x) => x.problem).filter((x) => x.args['file'] === 'well.png');
    expect(found.map((x) => x.code)).toEqual(['file_not_saved']);
    expect(wordsOf(found[0]!).text).toContain('“well.png”');
    // Chosen once more, it is all right.
    session.addFiles([new File(['picture'], 'well.png')]);
    await wait(5000);
    expect(session.lost).toEqual([]);
    expect(session.problems.some((x) => x.problem.code === 'file_not_saved')).toBe(false);
    expect(server.draft!.files.map((x) => x.name)).toEqual(['pump.png', 'well.png']);
});

test('One that could not be read for a moment only is saved', async () => {
    tool.needs = ['well.png'];
    const { server, session, type } = await open();
    session.addFiles([unreadable('well.png', 1)]);
    type('One');
    await wait(9000);
    expect(session).toMatchObject({ saving: 'saved', lost: [] });
    expect(server.draft!.files.map((x) => x.name)).toEqual(['well.png']);
});

test('One that the server does not take is named as well, as long as the form asks for it', async () => {
    tool.needs = ['well.mp4'];
    const { server, session, type } = await open();
    server.next(() => refusal(413, 'too_large'), UPLOAD);
    session.addFiles([new File(['film'], 'well.mp4')]);
    type('One');
    await wait(5000);
    expect(labelOf(server.book)).toBe('One');
    expect(session.saving).toBe('saved');
    expect(session.lost).toEqual([
        { name: 'well.mp4', why: expect.stringContaining('larger'), stays: false },
    ]);
    tool.needs = [];
    type('Two');
    await wait(5000);
    expect(session.lost).toEqual([]);
});

/** The picture of the first question. */
const shows = (form: Workbook, file: string): Workbook => withValue(form, 'survey', 0, 'image', file);
const filesOf = (server: ReturnType<typeof pretend>) =>
    server.draft!.files.map(({ name, sha256 }) => `${name}: ${server.text(sha256!)}`);

test('A lost file is named also while the form has mistakes or the converter loads, until no cell names it', async () => {
    const { server, editor, session, type } = await open();
    editor.change((form) => shows(form, 'well.png'));
    session.addFiles([unreadable('well.png')]);
    type('Hello ${nobody}');
    await wait(6000);
    expect(session.saving).toBe('saved');
    expect(session.lost.map((x) => x.name)).toEqual(['well.png']);
    tool.delay = 300_000;
    type('Hello');
    await wait(15_000);
    expect(server.draft).toMatchObject({ unfinished: true });
    expect(session).toMatchObject({ saving: 'saved', checking: true });
    expect(session.lost.map((x) => x.name)).toEqual(['well.png']);
    editor.change((form) => shows(form, 'farewell.png'));
    expect(session.lost).toEqual([]);
});

test('A file stays until the one that takes its place has arrived', async () => {
    const { server, session, type } = await open();
    session.addFiles([new File(['old'], 'well.png'), new File(['a'], 'a.png')]);
    await wait(3500);
    server.next(async (go) => {
        await new Promise((r) => setTimeout(r, 60_000));
        return go();
    }, UPLOAD);
    session.addFiles([new File(['new'], 'well.png')]);
    type('One');
    await wait(5000);
    expect(labelOf(server.book)).toBe('One');
    expect(filesOf(server)).toEqual(['well.png: old', 'a.png: a']);
    // Nobody asks the server for nothing meanwhile.
    const { length } = server.saves;
    await wait(40_000);
    expect(server.saves).toHaveLength(length);
    expect(session).toMatchObject({ saving: 'waiting', dirty: true });
    await wait(20_000);
    expect(filesOf(server)).toEqual(['well.png: new', 'a.png: a']);
    expect(session).toMatchObject({ saving: 'saved', dirty: false, lost: [] });
});

test('It stays for good when the new one cannot be saved, and the person hears of it', async () => {
    const { server, editor, session, type } = await open();
    editor.change((form) => shows(form, 'well.png'));
    session.addFiles([new File(['old'], 'well.png')]);
    await wait(3500);
    // Also one that has arrived, but was not saved yet.
    session.addFiles([new File(['middle'], 'well.png')]);
    await wait(100);
    session.addFiles([unreadable('well.png')]);
    type('One');
    await wait(6000);
    expect(filesOf(server)).toEqual(['well.png: middle']);
    expect(await (await session.contentOf('well.png'))!.text()).toBe('middle');
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    expect(session.lost).toEqual([{ name: 'well.png', why: expect.any(String), stays: true }]);
    session.heard();
    expect(session.lost).toEqual([]);
    // One that was taken away does not come back.
    session.removeFile('well.png');
    session.addFiles([unreadable('well.png')]);
    await wait(6000);
    expect(filesOf(server)).toEqual([]);
    expect(session.lost).toEqual([{ name: 'well.png', why: expect.any(String), stays: false }]);
});

test('A look that ends late does not put an older state over a newer one', async () => {
    const { server, session, type } = await open();
    tool.delay = 20_000;
    type('One');
    await wait(1500);
    type('Two');
    await wait(14_000);
    // The converter still looks at "One".
    const labels = () => server.saves.map((x) => labelOf(JSON.parse(server.text(x.workbook)!)));
    expect(labels()).toEqual(['Two']);
    type('Three');
    await wait(8000);
    // It has ended, and "Three" waits for the next look.
    expect(tool.seen.map(labelOf)).toEqual(['Owner', 'One', 'Three']);
    for (let i = 0; i < 40; i++) {
        type(`Three ${i}`);
        await wait(1000);
    }
    await wait(60_000);
    const order = ['Two', 'Three', ...Array.from({ length: 40 }, (_, i) => `Three ${i}`)];
    const places = labels().map((x) => order.indexOf(x));
    expect(places).not.toContain(-1);
    expect(places).toEqual([...places].sort((x, y) => x - y));
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    expect(labelOf(server.book)).toBe('Three 39');
    expect(server.draft!.unfinished).toBe(false);
});

test('What is undone while the converter is late is saved, although it was looked at before', async () => {
    const { server, editor, session, type } = await open();
    tool.delay = 20_000;
    type('One');
    await wait(1500);
    type('Two');
    await wait(14_000);
    expect(labelOf(server.book)).toBe('Two');
    editor.undo();
    await wait(60_000);
    expect(labelOf(server.book)).toBe('One');
    type('Three');
    await wait(60_000);
    expect(labelOf(server.book)).toBe('Three');
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
});

/** A letter that came as two signs. The server keeps it as one. */
const LETTER = '\u09A1\u09BC';

/** A question with choices from a table. */
const asks = (form: Workbook): Workbook =>
    withValue(form, 'survey', 0, 'type', 'select_one_from_file villages.csv');

test('A table without the usual columns is a mistake until the question names its own', async () => {
    const { server, editor, session } = await open();
    editor.change(asks);
    session.addFiles([new File(['id,village\n1,Char'], 'villages.csv')]);
    await wait(3500);
    expect(session.problems[0]).toMatchObject({
        problem: { code: 'file_columns_missing', args: { file: 'villages.csv' } },
        spot: { role: 'survey' },
    });
    expect(server.draft).toMatchObject({ unfinished: true });
    editor.change((form) => withValue(form, 'survey', 0, 'parameters', 'value=id label=village'));
    await wait(3500);
    expect(session.problems.map((x) => x.problem.code)).not.toContain('file_columns_missing');
    expect(server.draft).toMatchObject({ unfinished: false });
});

test('Of a table that only the server has, the first line is fetched once, and nobody waits long for it', async () => {
    tool.needs = ['villages.csv'];
    const server = pretend(asks(wells));
    server.otherSaves(asks(wells), [{ name: 'villages.csv', sha256: server.keep('id,village\n1,Char') }]);
    const part = `GET /api/v1/forms/f/versions/${server.draft!.id}/files/villages.csv`;
    server.next(slowly(60_000), part);
    const { session, type } = await open(server);
    type('One');
    await wait(9000);
    // Until then nobody knows whether it can be published.
    expect(labelOf(server.book)).toBe('One');
    expect(server.draft).toMatchObject({ unfinished: true });
    const codes = () => session.problems.map((x) => x.problem.code);
    expect(codes()).not.toContain('file_columns_missing');
    await wait(60_000);
    expect(codes()).toContain('file_columns_missing');
    // The server hears that the form it has from here is not finished.
    expect(server.draft).toMatchObject({ unfinished: true });
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
    type('Two');
    await wait(5000);
    expect(server.asked.filter((x) => x.includes('villages.csv'))).toHaveLength(1);
});

/** A draft that is not finished, because its table has other columns. */
function unfit() {
    const server = pretend(wells);
    const files = [{ name: 'villages.csv', sha256: server.keep('id,village\n1,Char') }];
    server.otherSaves(asks(wells), files, 'their form', true);
    return { server, part: `GET /api/v1/forms/f/versions/${server.draft!.id}/files/villages.csv` };
}

test('A draft whose table is read late, or not at all for now, is never called finished', async () => {
    for (const [way, needs] of [
        ['slow', 20_000],
        ['lost', 30_000],
    ] as const) {
        const { server, part } = unfit();
        if (way === 'slow') server.next(slowly(needs), part);
        else server.loseRequest(part);
        const { session, type } = await open(server);
        await wait(9500);
        type('One');
        await wait(5000);
        expect(labelOf(server.book)).toBe('One');
        for (const { unfinished } of server.saves) expect(unfinished).toBe(true);
        await wait(needs + 5000);
        expect(session.problems.map((x) => x.problem.code)).toContain('file_columns_missing');
        expect(session).toMatchObject({ saving: 'saved', dirty: false });
        // Whoever publishes at once waits for the table as well.
        scope.stop();
        scope = effectScope();
    }
    const { server, part } = unfit();
    server.next(slowly(20_000), part);
    const { session } = await open(server);
    const saved = session.save();
    await wait(30_000);
    expect(await saved).toBe(true);
    expect(server.draft).toMatchObject({ unfinished: true });
});

test('While a new table is on its way the form is as finished as the one before it lets it be', async () => {
    const { server, editor, session } = await open();
    editor.change(asks);
    session.addFiles([new File(['id,village\n1,Char'], 'villages.csv')]);
    await wait(5000);
    expect(await server.blocks()).toEqual([]);
    expect(server.draft).toMatchObject({ unfinished: true });
    server.next(slowly(600_000), UPLOAD);
    session.addFiles([new File(['name,label\n1,Char'], 'villages.csv')]);
    await wait(10_000);
    expect(session.problems.map((x) => x.problem.code)).not.toContain('file_columns_missing');
    expect(server.draft).toMatchObject({ unfinished: true });
    await wait(600_000);
    expect(filesOf(server)).toEqual(['villages.csv: name,label\n1,Char']);
    expect(server.draft).toMatchObject({ unfinished: false });
    // The other way round: only the next one lacks a column.
    server.next(slowly(600_000), UPLOAD);
    session.addFiles([new File(['\n'], 'villages.csv')]);
    editor.change((form) => says(form, 'One'));
    await wait(10_000);
    expect(session.problems.map((x) => x.problem.code)).toContain('file_headers_missing');
    expect(labelOf(server.book)).toBe('One');
    await wait(600_000);
    expect(server.draft).toMatchObject({ unfinished: true });
});

test('What was given up is not saved over the state of somebody else, although the converter still had it', async () => {
    const { server, session, type } = await open();
    server.otherSaves(says(wells, 'Theirs'));
    server.next(slowly(3000));
    type('Mine 1');
    await wait(1200);
    tool.delay = 12_000;
    await wait(2000);
    type('Mine 2');
    await wait(3500);
    expect(session.saving).toBe('conflict');
    const taken = session.takeTheirs();
    await wait(200);
    expect(await taken).toBe(true);
    type('Theirs, and a little more');
    await wait(60_000);
    const labels = server.saves.map((x) => labelOf(JSON.parse(server.text(x.workbook)!)));
    expect([...new Set(labels)]).toEqual(['Theirs, and a little more']);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });
});

test('A draft that somebody throws away while it is being looked at does not keep mine from being saved', async () => {
    const { server, session, type } = await open();
    server.otherSaves(says(wells, 'Theirs'));
    server.next(slowly(10_000), PART);
    type('Mine');
    await wait(8000);
    server.discard();
    await wait(20_000);
    // What is published is what mine began with.
    expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
    expect(labelOf(server.book)).toBe('Mine');
});

test('Whoever goes on with theirs twice keeps what they have written since the first time', async () => {
    const { server, editor, session, type } = await open();
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(3500);
    server.next(slowly(20_000), PART);
    const first = session.takeTheirs();
    await wait(1000);
    const second = session.takeTheirs();
    await wait(1000);
    expect(await second).toBe(true);
    type('Theirs, and a little');
    await wait(17_500);
    type('Theirs, and a little more');
    await wait(60_000);
    expect(await first).toBe(true);
    expect(labelOf(editor.book)).toBe('Theirs, and a little more');
    expect(labelOf(server.book)).toBe('Theirs, and a little more');
});

test('A table of the same name that somebody else has saved is not taken for mine', async () => {
    const { server, editor, session } = await open();
    editor.change(asks);
    await wait(4000);
    server.loseRequest();
    session.addFiles([new File(['name,label\n1,Mine'], 'villages.csv')]);
    await wait(4000);
    expect(session.saving).toBe('offline');
    server.otherSaves(editor.book, [{ name: 'villages.csv', sha256: server.keep('name,label\n1,Theirs') }]);
    returns.value++;
    await wait(5000);
    expect(session).toMatchObject({ saving: 'conflict', theirs: { person: { name: 'Karim' } } });
    // Mine is, also when the server has written its text differently.
    const mine = await open();
    mine.editor.change(asks);
    mine.server.loseAnswer();
    mine.session.addFiles([new File([`name,label\n1,${LETTER}`], 'villages.csv')]);
    await wait(4000);
    returns.value++;
    await wait(5000);
    expect(mine.session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
    expect(filesOf(mine.server)).toEqual([`villages.csv: name,label\n1,${composed(LETTER)}`]);
});

test('A copy is made although the server has cleaned up files that somebody else had taken out', async () => {
    const server = pretend(wells);
    const own = { name: 'old.png', sha256: server.keep('old') };
    server.otherSaves(wells, [own]);
    const { session, type } = await open(server);
    session.addFiles([new File(['pump'], 'pump.png')]);
    await wait(5000);
    expect(filesOf(server)).toEqual(['old.png: old', 'pump.png: pump']);
    await wait(2 * 86_400_000);
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(5000);
    expect(session.saving).toBe('conflict');
    const copy = session.keepAsCopy();
    await wait(1000);
    expect(await copy).toMatchObject({ id: 'copy1' });
    // The one that was chosen here is sent again, the other one is nowhere any more.
    const { files } = server.forms[0]!.draft;
    expect(files.map((x) => [x.name, server.text(x.sha256)])).toEqual([['pump.png', 'pump']]);
    expect(server.uploads.filter((x) => x === 'pump')).toHaveLength(2);
});

test('For a copy each file goes once, however many the server has cleaned up', async () => {
    const { server, session, type } = await open();
    const names = Array.from({ length: 12 }, (_, i) => `photo ${i}.jpg`);
    session.addFiles(names.map((name) => new File([name], name)));
    await wait(6000);
    await wait(2 * 86_400_000);
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(5000);
    expect(session.saving).toBe('conflict');
    // One more that has not arrived yet, because its way broke off.
    server.loseRequest(UPLOAD);
    server.loseRequest(UPLOAD);
    session.addFiles([new File(['late'], 'late.jpg')]);
    await wait(1000);
    server.uploads.length = 0;
    const copy = session.keepAsCopy();
    await wait(5000);
    expect(await copy).toMatchObject({ id: 'copy1' });
    const sent = [...names, 'late'];
    expect(server.uploads.filter((x) => sent.includes(x)).sort()).toEqual([...sent].sort());
    expect(server.forms[0]!.draft.files!.map((x) => x.name)).toEqual([...names, 'late.jpg']);
});

test('A file that the server names again after it was sent once more is left out of the copy', async () => {
    const { server, session, type } = await open();
    session.addFiles([new File(['pump'], 'pump.png'), new File(['well'], 'well.png')]);
    await wait(5000);
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(5000);
    for (let i = 0; i < 2; i++)
        server.next(
            () => refusal(422, 'invalid', { files: 'upload_missing' }, 'pump.png'),
            'POST /api/v1/projects/p/forms',
        );
    server.uploads.length = 0;
    const copy = session.keepAsCopy();
    await wait(5000);
    expect(await copy).toMatchObject({ id: 'copy1' });
    expect(server.uploads.filter((x) => ['pump', 'well'].includes(x))).toEqual(['pump']);
    expect(server.forms[0]!.draft.files!.map((x) => x.name)).toEqual(['well.png']);
});

test('A copy goes without a file that is neither on the server nor on this computer any more', async () => {
    const { server, session, type } = await open();
    const pump = new File(['pump'], 'pump.png');
    session.addFiles([pump]);
    await wait(5000);
    await wait(2 * 86_400_000);
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(5000);
    pump.slice = () => ({ arrayBuffer: () => Promise.reject(new Error('NotReadableError')) }) as never;
    const copy = session.keepAsCopy();
    await wait(5000);
    expect(await copy).toMatchObject({ id: 'copy1' });
    expect(server.forms[0]!.draft.files).toEqual([]);
});

test('What is undone while its refusal is on its way leaves no trouble behind', async () => {
    const { server, editor, session, type } = await open();
    server.next(async () => {
        await slowly(8000)(async () => new Response());
        return refusal(409, 'form_id_taken');
    });
    type('One');
    await wait(5000);
    expect(session.saving).toBe('saving');
    editor.undo();
    await wait(30_000);
    expect(session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
    expect(await session.save()).toBe(true);
});

test('Also while a film is on its way, whose own refusal stays in sight', async () => {
    const { server, editor, session, type } = await open();
    const late = (ms: number, code: string) => async () => {
        await new Promise((r) => setTimeout(r, ms));
        return refusal(409, code);
    };
    server.next(slowly(600_000), UPLOAD);
    session.addFiles([new File(['film'], 'well.mp4')]);
    await wait(100);
    server.next(late(8000, 'form_id_taken'));
    type('One');
    await wait(5000);
    editor.undo();
    await wait(30_000);
    expect(session).toMatchObject({ saving: 'waiting', refusal: '', dirty: true });
    await wait(600_000);
    expect(session).toMatchObject({ saving: 'saved', dirty: false });

    // The server takes no other film. That is not over when it has taken the words, or when there are none to take.
    server.next(late(10_000, 'project_archived'), UPLOAD);
    session.addFiles([new File(['another'], 'pump.mp4')]);
    await wait(5500);
    server.next(slowly(6000));
    type('Two');
    await wait(3_600_000);
    expect(labelOf(server.book)).toBe('Two');
    expect(session).toMatchObject({ saving: 'refused', refusal: errors('project_archived') });
    type('Three');
    editor.undo();
    await wait(3_600_000);
    expect(session).toMatchObject({ saving: 'refused', refusal: errors('project_archived') });
    expect(server.uploads.filter((x) => x === 'another')).toHaveLength(0);
    session.removeFile('pump.mp4');
    await wait(5000);
    expect(session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
});

test('A film that was refused only because a role changed on its way goes again by itself', async () => {
    const { server, session, type } = await open();
    server.next(async () => {
        await new Promise((r) => setTimeout(r, 10_000));
        return refusal(409, 'rights_changed');
    }, UPLOAD);
    session.addFiles([new File(['film'], 'well.mp4')]);
    await wait(5500);
    server.next(slowly(6000));
    type('One');
    await wait(60_000);
    expect(filesOf(server)).toEqual(['well.mp4: film']);
    expect(labelOf(server.book)).toBe('One');
    expect(session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
});

test('A table whose first line is refused, or cannot be read for a moment, is asked for again', async () => {
    const { server, part } = unfit();
    server.next(() => refusal(403, 'forbidden'), part);
    const { session, type } = await open(server);
    await wait(60_000);
    expect(server.draft).toMatchObject({ unfinished: true });
    type('One');
    await wait(5000);
    expect(session.problems.map((x) => x.problem.code)).toContain('file_columns_missing');
    expect(server.draft).toMatchObject({ unfinished: true });

    const other = await open();
    other.editor.change(asks);
    const file = new File(['id,village\n1,Char'], 'villages.csv');
    let times = 1;
    const { slice } = file;
    file.slice = (...at) => {
        const part = slice.apply(file, at);
        const text = () => (times-- > 0 ? Promise.reject(new Error('NotReadableError')) : part.text());
        return at[1]! > 1 ? (Object.assign(Object.create(part), { text }) as Blob) : part;
    };
    other.session.addFiles([file]);
    await wait(9000);
    expect(times).toBeLessThan(1);
    expect(other.session.problems.map((x) => x.problem.code)).toContain('file_columns_missing');
    expect(other.server.draft).toMatchObject({ unfinished: true });
});

test('As long as a table cannot be read only its first line is asked for again, and the converter rests', async () => {
    const { server, part } = unfit();
    for (let i = 0; i < 100; i++) server.next(() => refusal(503, 'busy'), part);
    const { session } = await open(server);
    await wait(3_000_000);
    expect(tool.seen.length).toBeLessThan(4);
    expect(server.saves).toHaveLength(0);
    await wait(60_000);
    expect(session.problems.map((x) => x.problem.code)).toContain('file_columns_missing');
    expect(tool.seen.length).toBeLessThan(5);
});

test('A table that went with a draft which is thrown away is read in the next one, and not without end', async () => {
    const codes = (of: Awaited<ReturnType<typeof open>>) => of.session.problems.map((x) => x.problem.code);
    /** Somebody throws the draft away and begins another one with the same table. */
    const replace = (server: ReturnType<typeof pretend>) => {
        const { files } = server;
        server.discard();
        server.otherSaves(says(asks(wells), 'Theirs'), files, 'their form', true);
    };
    const { server, part } = unfit();
    server.loseRequest(part);
    const lost = await open(server);
    await wait(5000);
    replace(server);
    await wait(3_600_000);
    // The server does not have it under this version any more. That says nothing about the form.
    expect(server.asked.filter((x) => x === part)).toHaveLength(2);
    expect(server.draft).toMatchObject({ by: 'other', unfinished: true });
    lost.type('Mine');
    await wait(5000);
    void lost.session.takeTheirs();
    await wait(5000);
    expect(codes(lost)).toContain('file_columns_missing');
    lost.type('Mine');
    await wait(5000);
    expect(server.draft).toMatchObject({ by: 'me', unfinished: true });

    // Also when the answer comes only after that, and when it was the same draft without the table for a while.
    for (const isSame of [false, true]) {
        const slow = unfit();
        const { id } = slow.server.draft!;
        slow.server.next(async () => {
            await new Promise((r) => setTimeout(r, 20_000));
            return refusal(404, 'not_found');
        }, slow.part);
        const late = await open(slow.server);
        replace(slow.server);
        if (isSame) slow.server.draft!.id = id;
        late.type('Mine');
        await wait(8000);
        expect(late.session.saving).toBe('conflict');
        void late.session.takeTheirs();
        await wait(30_000);
        expect(codes(late)).toContain('file_columns_missing');
    }
});

test('What another table of the same name begins with is not taken for this one', async () => {
    const server = pretend(asks(wells));
    const fits = { name: 'villages.csv', sha256: server.keep('name,label\n1,Char') };
    const other = { name: 'villages.csv', sha256: server.keep('id,village\n1,Char') };
    server.otherSaves(asks(wells), [fits], 'their form', false);
    server.next(async () => {
        await new Promise((r) => setTimeout(r, 20_000));
        return refusal(404, 'not_found');
    }, `GET /api/v1/forms/f/versions/${server.draft!.id}/files/villages.csv`);
    const { session, type } = await open(server);
    const codes = () => session.problems.map((x) => x.problem.code);
    server.discard();
    server.otherSaves(says(asks(wells), 'Second'), [other], 'their form', true);
    type('Mine');
    await wait(8000);
    void session.takeTheirs();
    await wait(60_000);
    expect(codes()).toContain('file_columns_missing');
    server.otherSaves(says(asks(wells), 'Third'), [fits], 'their form', false);
    type('Mine');
    await wait(8000);
    void session.takeTheirs();
    await wait(60_000);
    expect(codes()).not.toContain('file_columns_missing');
});

test('A table is read again as soon as what is on screen is a draft of its own', async () => {
    for (const isLate of [false, true]) {
        const server = pretend(asks(wells));
        const files = [{ name: 'villages.csv', sha256: server.keep('name,label\n1,Char') }];
        server.otherSaves(asks(wells), files);
        server.publish();
        server.otherSaves(asks(wells), files, 'their form', true);
        const part = `GET /api/v1/forms/f/versions/${server.draft!.id}/files/villages.csv`;
        if (isLate) server.next(slowly(80_000), part);
        else server.loseRequest(part);
        const { session, type } = await open(server);
        server.discard();
        await wait(60_000);
        type('Mine');
        await wait(30_000);
        expect(server.draft).toMatchObject({ by: 'me', unfinished: false });
        expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
        scope.stop();
        scope = effectScope();
    }
});

test('A file that the server refuses for good does not go again by itself', async () => {
    const { server, session } = await open();
    for (let i = 0; i < 100; i++) server.next(() => refusal(409, 'project_archived'), UPLOAD);
    session.addFiles([new File(['pump'], 'pump.png')]);
    await wait(3_600_000);
    expect(session).toMatchObject({ saving: 'refused', dirty: true });
    expect(server.asked.filter((x) => x === UPLOAD).length).toBeLessThan(4);
    // The project is in use again.
    server.calm();
    const saved = session.save();
    await wait(5000);
    expect(await saved).toBe(true);
    expect(filesOf(server)).toEqual(['pump.png: pump']);
});

test('Whose table it is shows in what is in it, also in two windows of one person and after publishing', async () => {
    const { server, editor, session } = await open();
    editor.change(asks);
    await wait(4000);
    server.loseRequest();
    session.addFiles([new File(['name,label\n1,This window'], 'villages.csv')]);
    await wait(4000);
    const theirs = [{ name: 'villages.csv', sha256: server.keep('name,label\n1,Other window') }];
    server.otherSaves(editor.book, theirs, 'my form', false, 'me');
    returns.value++;
    await wait(5000);
    expect(session.saving).toBe('conflict');

    const mine = await open();
    mine.editor.change(asks);
    mine.server.loseAnswer();
    mine.session.addFiles([new File([`name,label\n1,${LETTER}`], 'villages.csv')]);
    await wait(4000);
    mine.server.publish();
    returns.value++;
    await wait(5000);
    expect(mine.session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
});

const kinds = { csv: examples.text, xml: examples.xml, geojson: examples.geojson };
test.each(Object.entries(kinds))(
    'The pretended server keeps the text of a table like the real one: %s',
    (kind, all) => {
        for (const { name, typed, kept: text } of all)
            for (const one of [typed, text]) expect(respelt(`a.${kind}`, one), name).toBe(text);
    },
);

/** A question with choices from a table with all these letters, and the table saved with it. */
async function withTable(kind: string, all: typeof examples.text) {
    const name = `villages.${kind}`;
    const start = kind === 'xml' ? '<?xml version="1.0" encoding="us-ascii"?>' : '';
    const text = `${start}${all.map((x) => x.typed).join('\n')}`;
    const mine = new File([text], name);
    const { server, editor, session } = await open();
    editor.change((form) => withValue(form, 'survey', 0, 'type', `select_one_from_file ${name}`));
    await wait(4000);
    return { server, editor, session, name, text, mine };
}

test.each(Object.entries(kinds))(
    'A lost answer is no conflict with oneself, however the server writes the letters: %s',
    async (kind, all) => {
        // Nor when the table cannot be looked at for a while.
        for (const trouble of ['none', 'lost', 'busy']) {
            const { server, session, name, text, mine } = await withTable(kind, all);
            server.loseAnswer();
            session.addFiles([mine]);
            await wait(4000);
            expect(session.saving).toBe('offline');
            expect(filesOf(server)).toEqual([`${name}: ${respelt(name, text)}`]);
            expect(respelt(name, text)).not.toBe(text);
            const part = `GET /api/v1/forms/f/versions/${server.draft!.id}/files/`;
            if (trouble === 'lost') server.loseRequest(part);
            if (trouble === 'busy') server.next(() => refusal(503, 'busy'), part);
            const { length } = server.saves;
            returns.value++;
            await wait(40_000);
            expect(session).toMatchObject({ saving: 'saved', theirs: null, dirty: false });
            expect(server.saves).toHaveLength(length);
            scope.stop();
            scope = effectScope();
        }
    },
);

test.each(Object.entries(kinds))(
    'Another table of the same name is a conflict, and so is one that nobody can compare any more: %s',
    async (kind, all) => {
        for (const isGone of [false, true]) {
            const { server, editor, session, name, text, mine } = await withTable(kind, all);
            server.loseRequest();
            session.addFiles([mine]);
            await wait(4000);
            const theirs = respelt(name, text) + (isGone ? '' : '\u09a1');
            server.otherSaves(editor.book, [{ name, sha256: server.keep(theirs) }]);
            if (isGone) mine.text = () => Promise.reject(new DOMException('It has gone', 'NotReadableError'));
            returns.value++;
            await wait(40_000);
            expect(session.saving).toBe('conflict');
            scope.stop();
            scope = effectScope();
        }
    },
);

test('Who comes back after days sees that somebody else has saved, and files are sent again each time', async () => {
    const { server, editor, session, type } = await open();
    editor.change((form) => shows(form, 'b.png'));
    session.addFiles([new File(['picture'], 'b.png')]);
    await wait(5000);
    const mine = server.book;
    server.otherSaves(says(mine, 'Theirs'), []);
    await wait(26 * 3_600_000);
    type('Mine, the next morning');
    await wait(5000);
    expect(session.saving).toBe('conflict');
    const taken = session.takeTheirs();
    await wait(1000);
    expect(await taken).toBe(true);
    session.addFiles([new File(['film'], 'well.mp4')]);
    server.never = 'form_id_taken';
    for (const day of [1, 2, 3]) {
        type(`Day ${day}`);
        await wait(40_000);
        expect(session.saving).toBe('refused');
        await wait(26 * 3_600_000);
    }
    server.never = '';
    type('Right now');
    await wait(40_000);
    expect(session).toMatchObject({ saving: 'saved', dirty: false, lost: [] });
    expect(filesOf(server)).toEqual(['well.mp4: film']);
});

test('The file that is saved stays when the next one was cleaned up and the one after it is on its way', async () => {
    const { server, session, type } = await open();
    session.addFiles([new File(['saved'], 'well.png')]);
    await wait(4000);
    server.refuse(409, 'form_id_taken');
    session.addFiles([new File(['second'], 'well.png')]);
    type('One');
    await wait(5000);
    expect(session.saving).toBe('refused');
    await wait(26 * 3_600_000);
    server.next(slowly(600_000), UPLOAD);
    session.addFiles([new File(['third'], 'well.png')]);
    type('Two');
    await wait(60_000);
    expect(labelOf(server.book)).toBe('Two');
    expect(filesOf(server)).toEqual(['well.png: saved']);
    await wait(600_000);
    expect(filesOf(server)).toEqual(['well.png: third']);
    expect(session).toMatchObject({ saving: 'saved', dirty: false, lost: [] });
});

test('Trouble is over as soon as nothing is left to save', async () => {
    const { server, session, type, editor } = await open();
    server.loseRequest(UPLOAD);
    type('One');
    await wait(3500);
    expect(session.saving).toBe('offline');
    editor.undo();
    await wait(1500);
    expect(session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
    // Also when the converter only finds later that nothing is new.
    const late = unfit();
    late.server.next(slowly(8000), late.part);
    late.server.loseRequest(UPLOAD);
    const again = await open(late.server);
    again.session.check();
    await wait(60_000);
    expect(again.session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
    // Or when it cannot look at the form any more, which was to be called finished.
    const other = pretend(wells, { unfinished: true });
    other.loseRequest(UPLOAD);
    const third = await open(other);
    await wait(1000);
    expect(third.session.saving).toBe('offline');
    tool.broken = true;
    third.session.check();
    await wait(1000);
    expect(third.session).toMatchObject({ saving: 'saved', refusal: '', dirty: false });
});

test('A state that the server has already is not saved once more when the converter comes to it late', async () => {
    const { server, session, type } = await open();
    type('One');
    await wait(4000);
    tool.delay = 6000;
    session.check();
    await wait(100);
    type('Two');
    await wait(20_000);
    expect(server.saves.map((x) => labelOf(JSON.parse(server.text(x.workbook)!)))).toEqual(['One', 'Two']);
    expect(session.saving).toBe('saved');
});

test('A file name that the server does not take holds up nothing else', async () => {
    const { server, editor, session } = await open();
    const long = `${'a picture from a page '.repeat(10)}.jpg`;
    editor.change((form) => shows(form, long));
    session.addFiles([new File(['x'], long)]);
    await wait(5000);
    expect(session.saving).toBe('saved');
    expect(session.lost).toMatchObject([{ name: long, why: errors('file_name') }]);
    expect(filesOf(server)).toEqual([]);
});

test('A file that goes while it is being sent is named, and any other refusal is tried again', async () => {
    const { server, editor, session } = await open();
    editor.change((form) => shows(form, 'well.png'));
    const file = new File(['film'], 'well.png');
    // The browser sends nothing then, and the server stops waiting.
    server.next(async () => {
        await new Promise((r) => setTimeout(r, 10_000));
        vi.spyOn(file, 'slice').mockReturnValue(unreadable('well.png').slice());
        return refusal(408, 'too_slow');
    }, UPLOAD);
    session.addFiles([file]);
    await wait(15_000);
    expect(session).toMatchObject({ saving: 'saved', lost: [{ name: 'well.png' }] });
    server.next(() => refusal(409, 'conflict'), UPLOAD);
    session.addFiles([new File(['picture'], 'well.png')]);
    await wait(1000);
    expect(session.saving).toBe('refused');
    await wait(60_000);
    expect(session).toMatchObject({ saving: 'saved', lost: [], dirty: false });
    expect(filesOf(server)).toEqual(['well.png: picture']);
});

/** The same numbers for the same seed. */
const dice = (seed: number) => () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 2 ** 32;
};

test.each(Array.from({ length: 100 }, (_, i) => i))('In any order, round %i', async (seed) => {
    const { server, editor, session, type } = await open();
    const random = dice(seed);
    const any = <T>(all: readonly T[]): T => all[Math.floor(random() * all.length)]!;
    const NAMES = ['a.png', 'b.png'];
    const TABLE = 'villages.csv';
    /** When each state came on screen, and the last file that was chosen for each name. */
    const shown: Workbook[] = [];
    const chosen = new Map<string, { text: string | undefined; good: boolean }>();
    const same = (one: unknown, other: unknown) => JSON.stringify(one) === JSON.stringify(other);
    scope.run(() =>
        watch(
            () => editor.book,
            (now) => shown.push(now),
            { flush: 'sync', immediate: true },
        ),
    );

    let checked = 0;
    let least = 0;
    let n = 0;
    // The state of somebody else has come on screen: what was there before never comes back.
    const { replace } = editor;
    editor.replace = (next) => {
        least = shown.length;
        chosen.clear();
        replace(next);
    };
    /** Whether a form can be published: without mistakes, and with the columns that a question needs in its table. */
    function isFit(book: Workbook, files: readonly { name: string; sha256?: string }[]): boolean {
        const table = String(book.sheets[0]!.rows[0]!.cells[0]).includes(TABLE)
            ? files.find((x) => x.name === TABLE)?.sha256
            : undefined;
        return !labelOf(book).includes('${') && (!table || server.text(table)!.startsWith('name,label'));
    }
    function check() {
        for (; checked < server.saves.length; checked++) {
            const { workbook, xform, unfinished, files } = server.saves[checked]!;
            const book = JSON.parse(server.text(workbook)!) as Workbook;
            if (!unfinished) {
                expect(isFit(book, files!)).toBe(true);
                expect(server.text(xform)!.replace(/ \(\d+\)$/, '')).toBe(`form: ${labelOf(book)}`);
            }
            const last = shown.findLastIndex((x) => same(x, book));
            expect(last).toBeGreaterThanOrEqual(least);
            // It may have been there before as well, when somebody has undone something.
            least = shown.findIndex((x, i) => i >= least && same(x, book));
        }
        // The page cannot know yet that somebody else has saved.
        if (session.saving !== 'saved' || session.savedAt !== server.draft?.at) return;
        expect(server.book).toEqual(JSON.parse(JSON.stringify(editor.book)));
        const there = new Map(server.files.map((x) => [x.name, server.text(x.sha256)]));
        expect([...there.keys()].sort()).toEqual(session.files.map((x) => x.name).sort());
        const cell = String(editor.book.sheets[0]!.rows[0]!.cells[3] ?? '');
        for (const [name, { text, good }] of chosen) {
            if (good) expect(there.get(name)).toBe(text);
            else expect(there.get(name)).not.toBe(text);
            if (cell === name) expect(session.lost.some((x) => x.name === name)).toBe(!good);
        }
    }

    const ways: (() => unknown)[] = [
        () => type(`Label ${++n}`),
        () => type(`Label ${++n}`),
        () => type(`Label ${++n} \${nobody}`),
        () => editor.undo(),
        () => editor.redo(),
        () => editor.change((form) => shows(form, any([...NAMES, '']))),
        () => {
            const name = any(NAMES);
            chosen.set(name, { text: `picture ${++n}`, good: true });
            session.addFiles([new File([`picture ${n}`], name)]);
        },
        () => {
            const name = any(NAMES);
            chosen.set(name, { text: 'picture', good: false });
            session.addFiles([unreadable(name)]);
        },
        () => {
            const name = any(NAMES);
            chosen.delete(name);
            session.removeFile(name);
        },
        () =>
            editor.change((form) =>
                withValue(form, 'survey', 0, 'type', any(['text', `select_one_from_file ${TABLE}`])),
            ),
        () => {
            const text = `${any(['name,label', 'name,label', 'id,village', ''])}\n${++n},${LETTER}`;
            chosen.set(TABLE, { text: composed(text), good: true });
            session.addFiles([new File([text], TABLE)]);
        },
        () => {
            chosen.set(TABLE, { text: undefined, good: true });
            session.useList(TABLE, 'l1');
        },
        // Somebody else. A question about it stays until the person has answered.
        () =>
            server.otherSaves(
                any([says(wells, `Theirs ${++n}`), asks(says(wells, `Theirs ${n}`))]),
                any([[], [{ name: TABLE, sha256: server.keep(`${any(['name,label', 'id'])}\n${n}`) }]]),
                `form: Theirs ${n}`,
                true,
            ),
        () => random() < 0.3 && server.discard(),
        () => session.theirs && void session.takeTheirs().catch(() => undefined),
        () => session.theirs && void session.takeTheirs().catch(() => undefined),
        () => session.theirs && void session.keepAsCopy().catch(() => undefined),
        // Days go by, and the server cleans up.
        () => random() < 0.2 && wait(26 * 3_600_000),
        () => server.next(slowly(random() * 60_000), any([PART, UPLOAD, undefined])),
        () => server.loseRequest(any([PART, UPLOAD, undefined])),
        () => server.next(slowly(random() * 60_000), any([UPLOAD, undefined])),
        () => server.loseRequest(any([UPLOAD, undefined])),
        () => server.loseAnswer(),
        () => server.refuse(503, 'busy'),
        // Nobody can publish one with mistakes.
        () => server.draft?.unfinished === false && server.publish(),
        () => (tool.delay = any([10, 100, 3000, 12_000, 40_000])),
        () => (tool.broken = !tool.broken),
        () => returns.value++,
        () => void session.save(),
        () => session.check(),
    ];
    for (let i = 0; i < 40; i++) {
        await any(ways)();
        await wait(any([0, 0, 50, 1000, 3000, 8000, 30_000]));
        check();
    }
    Object.assign(tool, { broken: false, delay: 100 });
    server.calm();
    returns.value++;
    await wait(900_000);
    if (session.theirs) {
        // A copy was made, so the page would be left now; or nobody has answered yet.
        expect(session.saving).toBe('conflict');
        const taken = session.takeTheirs();
        await wait(60_000);
        expect(await taken).toBe(true);
        await wait(60_000);
    }
    expect(session).toMatchObject({ saving: 'saved', checking: false, theirs: null });
    if (server.draft?.by === 'me') expect(server.draft.unfinished).toBe(!isFit(server.book, server.files));
    check();
});

test('A copy of what is on screen takes along the files that can be read', async () => {
    const { server, session, type } = await open();
    server.otherSaves(says(wells, 'Theirs'));
    type('Mine');
    await wait(3500);
    expect(session.saving).toBe('conflict');
    session.addFiles([unreadable('well.png'), new File(['pump'], 'pump.png')]);
    const copy = session.keepAsCopy();
    await wait(1000);
    expect(await copy).toMatchObject({ id: 'copy1' });
    expect(server.forms[0]!.draft.files.map((x) => x.name)).toEqual(['pump.png']);
    expect(server.uploads.filter((x) => x === 'pump')).toHaveLength(1);
});

test('A list that the converter makes itself is sent once', async () => {
    tool.itemsets = 'list_name,name\nvillages,1';
    const { server, type } = await open();
    type('One');
    await wait(3500);
    type('Two');
    await wait(3500);
    expect(server.saves).toHaveLength(2);
    expect(server.uploads.filter((x) => x === tool.itemsets)).toHaveLength(1);
});

test('Trouble stays in sight until the server has taken the form', async () => {
    const { server, session, type } = await open();
    const states: string[] = [];
    scope.run(() =>
        watch(
            () => session.saving,
            (now) => states.push(now),
            { flush: 'sync' },
        ),
    );
    // Each try sends two texts at a time.
    for (let i = 0; i < 6; i++) server.loseRequest(UPLOAD);
    type('One');
    await wait(4000);
    expect(await session.save()).toBe(false);
    await wait(31_000);
    expect(states).toEqual(['waiting', 'saving', 'offline']);
    expect(session.dirty).toBe(true);
    await wait(31_000);
    expect(states.slice(3)).toEqual(['saved']);
});

test('Who listens or reads hears that all is saved again only when it is', async () => {
    const { server, editor, session, type } = await open();
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp(SaveState).provide(editorKey, editor).provide(sessionKey, session);
    app.mount(root);
    const status = root.querySelector('[role=status]')!;
    const heard: string[] = [];
    new MutationObserver(() => heard.push(status.textContent)).observe(status, {
        childList: true,
        characterData: true,
        subtree: true,
    });
    const dialog = () => document.querySelector('dialog[open]');
    const button = (of: Element, name: string) =>
        [...of.querySelectorAll('button')].find((x) => x.textContent.trim() === name)!;
    type('Calm');
    await wait(3500);
    expect(heard).toEqual([]);
    for (let i = 0; i < 8; i++) server.loseRequest(UPLOAD);
    type('One');
    await wait(4000);
    button(root, 'No connection').click();
    await wait(100);
    // It did not work, and the explanation is still there.
    button(dialog()!, 'Save now').click();
    await wait(100);
    expect(dialog()!.textContent).toContain('The server cannot be reached');
    await wait(62_000);
    expect(heard).toEqual(['No connection']);
    expect(dialog()).not.toBeNull();
    button(dialog()!, 'Save now').click();
    await wait(1000);
    expect(session.saving).toBe('saved');
    expect(heard).toEqual(['No connection', 'Everything is saved again']);
    expect(dialog()).toBeNull();

    // A file that is lost is no trouble with saving, and says more on a press.
    tool.needs = ['well.png'];
    session.check();
    await wait(1000);
    session.addFiles([unreadable('well.png')]);
    await wait(5000);
    expect(heard.at(-1)).toBe('One file is not saved');
    button(root, 'One file is not saved').click();
    await wait(100);
    expect(dialog()!.textContent).toContain('“well.png” is not saved. It can no longer be read here');
    app.unmount();
    root.remove();
});

test('Trouble from before is spoken too, and a file whose place is kept is named until somebody has read it', async () => {
    const { server, editor, session, type } = await open();
    editor.change((form) => shows(form, 'well.png'));
    session.addFiles([new File(['old'], 'well.png')]);
    await wait(3500);
    for (let i = 0; i < 2; i++) server.loseRequest(UPLOAD);
    type('One');
    await wait(4000);
    expect(session.saving).toBe('offline');
    const root = document.body.appendChild(document.createElement('div'));
    const app = createApp(SaveState).provide(editorKey, editor).provide(sessionKey, session);
    app.mount(root);
    const status = root.querySelector('[role=status]')!;
    // A screen reader speaks only of what changes while it is there.
    expect(status.textContent).toBe('');
    await wait();
    expect(status.textContent).toBe('No connection');
    returns.value++;
    await wait(1000);
    expect(status.textContent).toBe('Everything is saved again');

    session.addFiles([unreadable('well.png')]);
    await wait(5000);
    expect(status.textContent).toBe('One file is not saved');
    const button = root.querySelector('button')!;
    button.focus();
    button.click();
    await wait(100);
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('The one that was there before stays in the form.');
    dialog.querySelector<HTMLElement>('button[aria-label="Close"]')!.click();
    await wait(1000);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(session.lost).toEqual([]);
    expect(root.querySelector('button')).toBeNull();
    // Whoever uses the keyboard is still at this place.
    expect(document.activeElement).toBe(root.querySelector('.save-state'));
    app.unmount();
    root.remove();
});

test('Lists that the form fills itself are not called unused', async () => {
    const { editor, session } = await open();
    editor.change((form) => ({
        ...form,
        sheets: [...form.sheets, sheet('entities', 'list_name | label', [['wells', '${owner}']])],
    }));
    session.addFiles([new File(['x'], 'old.csv')]);
    await wait(1500);
    expect(tool.files).toEqual(['old.csv', 'wells.csv']);
    expect(session.problems.flatMap((x) => x.problem.args['file'] ?? [])).toEqual(['old.csv']);
});

test('Nothing goes on after the page is left', async () => {
    const { server, type } = await open();
    type('One');
    scope.stop();
    await wait(60_000);
    expect(server.saves).toHaveLength(0);
    expect(tool.seen).toHaveLength(1);
});

test('A refused session of another kind does not look like a conflict', async () => {
    const { server, session, type } = await open();
    server.next(() => refusal(403, 'forbidden'));
    type('One');
    await wait(3500);
    expect(session).toMatchObject({ saving: 'refused', theirs: null });
});
