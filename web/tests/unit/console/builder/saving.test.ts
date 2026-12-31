// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { type EffectScope, effectScope } from 'vue';
import { createEditor } from '@/console/areas/builder/editor';
import { withValue } from '@/console/areas/builder/model/sheets';
import { createSession, openBuilding } from '@/console/areas/builder/saving';
import { s } from '@/console/areas/builder/words';
import type { Brought } from '@/console/areas/forms/bring';
import { f } from '@/console/areas/forms/words';
import type { Problem, Workbook } from '@/converter/types';
import { returns } from '@/lib/api/connection';
import type { FormOut } from '@/lib/api/types.gen';
import { setLocale } from '@/lib/i18n';
import { snack } from '@/ui/snackbar';
import { book, sheet } from './forms';
import { pretend, refusal } from './pretended';

// The form on screen is checked and saved while somebody works on it. The converter and the server are pretended,
// so that they can be slow, refuse, lose an answer, or have heard from somebody else.

const tool = {
    delay: 100,
    running: 0,
    most: 0,
    seen: [] as Workbook[],
    files: [] as string[],
    broken: false,
};
const labelOf = (form: Workbook) => String(form.sheets[0]!.rows[0]!.cells[2]);
vi.mock('@/console/areas/forms/bring', async (original) => ({
    ...(await original<object>()),
    async make(form: Workbook, _known: unknown, files: string[] = []): Promise<Brought> {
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
            xform: wrong ? null : `form: ${labelOf(form)}`,
            source: null,
            workbook: form,
            itemsets: null,
            errors: wrong ? [problem('reference_unknown', 'error')] : [],
            notes: [
                problem('label_missing', 'warning'),
                ...files.map((file) => problem('media_file_unused', 'warning', { file })),
            ],
            formId: 'wells',
        };
    },
    spreadsheetOf: async (form: Workbook) => new Blob([`xlsx: ${labelOf(form)}`]),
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
    await Promise.all([f.load(), s.load()]);
    vi.useFakeTimers({ now: new Date('2026-12-27T08:00:00Z') });
    Object.assign(tool, { delay: 100, running: 0, most: 0, seen: [], files: [], broken: false });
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
