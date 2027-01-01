// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Correcting a record that was finished: who may, what is sent again, and what the office decided.
import { randomBytes } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { Field, at, noNetwork } from './field';
import type { FakeServer } from './server';

const day = 24 * 3_600_000;
const photo = randomBytes(200_000);

const keeping = (keep_sent_days: number, allow_edit_sent = false) => ({
    settings: { auto_send: true, keep_sent_days, allow_edit_sent },
});

const summary = async (f: Field, id: string) => (await f.do(() => f.vault.records.open(id))).summary;

/** The sealed files that came with the newest package. */
const filesSent = (s: FakeServer) => ([...s.packages.values()].at(-1)?.payload.files as unknown[])?.length;

describe('the files of a corrected record', () => {
    it('are not sent again when the server has them', async () => {
        const f = await Field.ready();
        const first = await f.record({ files: { 'a.jpg': photo, 'b.jpg': 'the second' } });
        await f.sync();
        expect(filesSent(f.server)).toBe(2);
        const second = await f.draft({ corrects: first.id });
        // One photo is taken again, one is new, and one stays.
        await f.do(async () => {
            for (const name of ['b.jpg', 'c.jpg'])
                await f.vault.files.add(second.id, name, 'image/jpeg', new Blob([`new ${name}`]));
            await f.engine.finalise(second.id);
        });
        await f.sync();
        expect(filesSent(f.server)).toBe(2);
        const third = await f.record({ corrects: second.id });
        await f.sync();
        expect(filesSent(f.server)).toBe(0);
        for (const { instance } of [second, third]) {
            const files = f.server.records.get(instance)?.files.map((x) => [x.name, x.bytes.toString()]);
            expect(new Map(files as [string, string][])).toEqual(
                new Map([
                    ['a.jpg', photo.toString()],
                    ['b.jpg', 'new b.jpg'],
                    ['c.jpg', 'new c.jpg'],
                ]),
            );
        }
        expect(await f.states()).toEqual(['sent', 'sent', 'sent']);
    });

    it('go with it while the first record is not known to have arrived', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const first = await f.record({ files: { 'a.jpg': 'one' } });
        const second = await f.record({ corrects: first.id });
        f.direct();
        await f.sync();
        await f.sync();
        expect(f.server.packages.size).toBe(2);
        expect(filesSent(f.server)).toBe(1);
        expect(f.server.records.get(second.instance)?.files[0]?.bytes.toString()).toBe('one');
    });

    it('go with it when the server put the first record aside, or cannot compare them', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [s.recipient] } });
        });
        await f.accept('secret');
        f.server.quarantine = () => 'late';
        const first = await f.record({ files: { 'a.jpg': 'one' } });
        await f.sync();
        f.server.quarantine = () => undefined;
        await f.record({ corrects: first.id });
        await f.sync();
        expect(filesSent(f.server)).toBe(1);

        const secret = await f.record({ form: 'secret', files: { 'a.jpg': 'one' } });
        await f.sync();
        await f.record({ form: 'secret', corrects: secret.id });
        await f.sync();
        expect(filesSent(f.server)).toBe(1);
    });

    it('go with it when it is sealed again after a refusal', async () => {
        const f = await Field.ready();
        const first = await f.record({ files: { 'a.jpg': 'one' } });
        await f.sync();
        const second = await f.record({ corrects: first.id });
        f.server.reject = () => 'bad_content';
        await f.sync();
        expect(await summary(f, second.id)).toMatchObject({ state: 'attention', reason: 'bad_content' });
        f.server.reject = () => undefined;
        await f.do(() => f.engine.retry(second.id));
        await f.sync();
        expect(filesSent(f.server)).toBe(1);
        expect(f.server.records.get(second.instance)?.files[0]?.bytes.toString()).toBe('one');
    });
});

describe('who may correct a record', () => {
    const closed = { settings: { auto_send: true, keep_sent_days: 30, allow_edit_sent: false } };

    it('is said by the form, by the office for one record, and by the rights of the person', async () => {
        const f = await Field.ready((s) => {
            s.addForm('open');
            s.addForm('closed', closed);
        });
        const may = async (id: string) => (await summary(f, id)).mayCorrect;
        const free = await f.record({ form: 'open' });
        const fixed = await f.record({ form: 'closed' });
        expect([await may(free.id), await may(fixed.id)]).toEqual([true, false]);
        await f.sync();
        expect([await may(free.id), await may(fixed.id)]).toEqual([true, false]);
        await expect(f.draft({ form: 'closed', corrects: fixed.id })).rejects.toMatchObject({
            code: 'edit_not_allowed',
        });

        // The office looks at both: it changed one itself, and sends the other one back.
        f.server.review(free.instance, 'approved', { may_edit: false });
        f.server.review(fixed.instance, 'has_issues', { may_edit: true, note: 'The age is missing' });
        await f.sync();
        expect(await summary(f, free.id)).toMatchObject({ review: 'approved', mayCorrect: false });
        expect(await summary(f, fixed.id)).toMatchObject({
            review: 'has_issues',
            note: 'The age is missing',
            mayCorrect: true,
            correctedBy: '',
        });

        f.server.put('project', 'project-1', { name: 'P', capabilities: ['submission.edit'] });
        await f.sync();
        expect(await may(free.id)).toBe(true);
        // One correction at a time, and it does not count as a new record of a closed form.
        const better = await f.draft({ form: 'closed', corrects: fixed.id });
        expect(await summary(f, fixed.id)).toMatchObject({ mayCorrect: false, correctedBy: better.id });
        await expect(f.draft({ form: 'closed', corrects: fixed.id })).rejects.toMatchObject({
            code: 'edit_not_allowed',
        });
        await f.do(() => f.vault.records.discard(better.id));
        expect(await may(fixed.id)).toBe(true);
        await expect(f.draft({ corrects: 'unknown' })).rejects.toMatchObject({ code: 'not_found' });
        const draft = await f.draft({ form: 'open' });
        await expect(f.draft({ form: 'open', corrects: draft.id })).rejects.toMatchObject({
            code: 'not_found',
        });
    });

    it('may do it once more when the server put the correction aside and asks again', async () => {
        const f = await Field.ready();
        const first = await f.record();
        await f.sync();
        f.server.quarantine = () => 'edit_not_allowed';
        const second = await f.record({ corrects: first.id });
        await f.sync();
        expect(await summary(f, second.id)).toMatchObject({ state: 'sent', reason: 'edit_not_allowed' });
        f.server.review(first.instance, 'received', { may_edit: false });
        await f.sync();
        expect((await summary(f, first.id)).mayCorrect).toBe(false);
        f.server.review(first.instance, 'has_issues', { may_edit: true, note: 'Please look again' });
        await f.sync();
        expect(await summary(f, first.id)).toMatchObject({ mayCorrect: true, correctedBy: second.id });
        f.server.quarantine = () => undefined;
        const third = await f.record({ corrects: first.id });
        expect(await summary(f, first.id)).toMatchObject({ mayCorrect: false, correctedBy: third.id });
        await f.sync();
        expect(f.server.records.get(third.instance)?.replaces).toBe(first.instance);
        expect((await summary(f, first.id)).mayCorrect).toBe(false);
    });

    it('keeps a record that the office sent back until it is corrected', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', {
                settings: { auto_send: true, keep_sent_days: 1, allow_edit_sent: true },
            });
        });
        const [back, fine] = [await f.record(), await f.record()];
        await f.sync();
        f.server.review(back.instance, 'has_issues', { may_edit: true, note: 'Which village?' });
        f.server.review(fine.instance, 'approved');
        await f.sync();
        /** What is left after three days in a drawer. */
        const left = async () => {
            f.world.now += 3 * day;
            await f.reopen({ unlock: true });
            await f.sync();
            return (await f.do(() => f.vault.records.list('sent'))).map((r) => r.id);
        };
        expect(await left()).toEqual([back.id]);
        await f.record({ corrects: back.id });
        await f.sync();
        // The correction is what counts now.
        f.server.delete('submission', `review-${back.instance}`);
        await f.sync();
        expect(await left()).toEqual([]);
    });
});

describe('a copy that was deleted', () => {
    const requests = (f: Field) => f.do(() => f.vault.records.farRequests());

    it('changes nothing in what may be done with the others of its record', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', keeping(1));
            s.put('project', 'project-1', { name: 'P', capabilities: ['submission.edit'] });
        });
        const first = await f.record();
        await f.sync();
        f.world.now += 0.6 * day;
        await f.reopen({ unlock: true });
        const second = await f.record({ corrects: first.id });
        await f.sync();
        expect((await summary(f, second.id)).mayCorrect).toBe(true);
        f.world.now += 0.6 * day;
        await f.reopen({ unlock: true });
        await f.sync();
        expect((await f.do(() => f.vault.records.list('sent'))).map((r) => r.id)).toEqual([second.id]);
        expect((await summary(f, second.id)).mayCorrect).toBe(true);
        // What somebody else has sent she cannot see here, however many revisions have come from her.
        f.server.review(second.instance, 'received', { revision: 3 });
        await f.sync();
        expect((await summary(f, second.id)).mayCorrect).toBe(false);
    });

    it('is not taken for one on another device', async () => {
        const f = await Field.ready((s) => void s.addForm('form-1', keeping(30, true)));
        const first = await f.record();
        await f.sync();
        const second = await f.draft({ corrects: first.id });
        // From now on the office wants no copies here.
        f.server.addForm('form-1', keeping(0, true));
        await f.sync();
        // So the copy goes with the receipt, before the server has said anything about it.
        f.between(at('GET', '/pull', () => noNetwork));
        await f.do(() => f.engine.finalise(second.id));
        await f.sync();
        expect((await f.do(() => f.vault.records.list('final', 'sent'))).map((r) => r.id)).toEqual([
            first.id,
        ]);
        const corrected = { corrected: true, correctedBy: '', elsewhere: false, mayCorrect: false };
        expect(await summary(f, first.id)).toMatchObject(corrected);
        f.direct();
        await f.sync();
        expect(await summary(f, first.id)).toMatchObject({ ...corrected, review: '', mayForget: true });
    });

    it('is told of when the office asks to correct its record, with the day it was sent', async () => {
        const f = await Field.ready();
        const [gone, here] = [await f.record(), await f.record()];
        await f.sync();
        const at = (await summary(f, gone.id)).sentAt;
        await f.do(() => f.vault.records.forget([gone.id]));
        await f.sync();
        expect(await requests(f)).toEqual([]);
        for (const r of [gone, here])
            f.server.review(r.instance, 'has_issues', { may_edit: true, note: 'Which village?' });
        const [device] = f.server.devices.values();
        const tablet = { instance: 'uuid:t', form: 'form-1', state: 'has_issues', note: '', revision: 1 };
        f.server.put('submission', 'record-t', { ...tablet, may_edit: true, lists: 'done' }, device!.account);
        await f.sync();
        expect(await requests(f)).toEqual([
            { id: f.server.itemOf(gone.instance), form: 'form-1', note: 'Which village?', sentAt: at },
            { id: 'record-t', form: 'form-1', note: '', sentAt: 0 },
        ]);
        f.server.review(gone.instance, 'approved');
        f.server.delete('submission', 'record-t');
        await f.sync();
        expect(await requests(f)).toEqual([]);
    });

    // Whichever of the two the server names last: its IDs go by the time at which a record arrived.
    it.each(['a-record', 'z-record'])(
        'is not asked for while its correction is on the way (%s)',
        async (id) => {
            const f = await Field.ready((s) => void s.addForm('form-1', keeping(1, true)));
            const first = await f.record();
            await f.sync();
            const second = await f.draft({ corrects: first.id });
            f.world.now += 2 * day;
            await f.reopen({ unlock: true });
            await f.sync();
            expect(await f.states()).toEqual(['draft']);
            f.server.review(first.instance, 'has_issues', { may_edit: true });
            await f.sync();
            expect(await requests(f)).toEqual([]);
            // A record of another form can have the same ID, where forms make it from an answer.
            const [device] = f.server.devices.values();
            const other = {
                instance: first.instance,
                form: 'form-2',
                state: 'has_issues',
                note: '',
                revision: 1,
            };
            f.server.put('submission', id, { ...other, may_edit: true, lists: 'done' }, device!.account);
            await f.sync();
            const ofOther = [{ id, form: 'form-2', sentAt: 0 }];
            expect(await requests(f)).toMatchObject(ofOther);
            const notes = await f.do(() =>
                f.vault.db.read(['past'], (tx) => tx.objectStore('past').getAll()),
            );
            expect(notes).toMatchObject([{ form: 'form-1', item: f.server.itemOf(first.instance) }]);
            // The same without the note about the copy: the correction itself says what it corrects.
            await f.do(() => f.vault.db.write(['past'], (tx) => tx.objectStore('past').clear()));
            expect(await requests(f)).toMatchObject(ofOther);
            await f.do(() => f.vault.db.write(['past'], (tx) => tx.objectStore('past').put(notes[0]!)));
            // Sent, its copy gone, and nothing heard of it yet.
            f.server.addForm('form-1', keeping(0, true));
            await f.sync();
            f.between(at('GET', '/pull', () => noNetwork));
            await f.do(() => f.engine.finalise(second.id));
            await f.sync();
            expect(await f.states()).toEqual([]);
            expect(await requests(f)).toMatchObject(ofOther);
            f.direct();
            await f.sync();
            expect(await requests(f)).toMatchObject(ofOther);
        },
    );

    it('is asked for again when its correction is given up', async () => {
        const f = await Field.ready((s) => void s.addForm('form-1', keeping(1, true)));
        const first = await f.record();
        await f.sync();
        const second = await f.draft({ corrects: first.id });
        f.world.now += 2 * day;
        await f.reopen({ unlock: true });
        await f.sync();
        f.server.review(first.instance, 'has_issues', { may_edit: true });
        await f.sync();
        expect(await requests(f)).toEqual([]);
        await f.do(() => f.vault.records.discard(second.id));
        expect(await requests(f)).toHaveLength(1);
    });

    it('leaves no note once the server does not have the record any more', async () => {
        const f = await Field.ready();
        const r = await f.record();
        await f.sync();
        await f.do(() => f.vault.records.forget([r.id]));
        const notes = () => f.do(() => f.vault.db.read(['past'], (tx) => tx.objectStore('past').getAll()));
        await f.sync();
        expect(await notes()).toMatchObject([{ instance: r.instance, item: f.server.itemOf(r.instance) }]);
        f.server.delete('submission', f.server.itemOf(r.instance));
        await f.sync();
        expect(await notes()).toEqual([]);
    });

    it('does not count as a correction once the server was put back to a time before it', async () => {
        const f = await Field.ready();
        const first = await f.record();
        await f.sync();
        f.world.now += 1000;
        const second = await f.record({ corrects: first.id });
        await f.sync();
        await f.do(() => f.vault.records.forget([second.id]));
        // The backup holds the record, but not its correction.
        f.server.records.delete(second.instance);
        f.server.startAgain();
        f.server.review(first.instance, 'has_issues', { may_edit: true, note: 'Which village?' });
        for (let i = 0; i < 2; i++) await f.sync();
        expect(await requests(f)).toMatchObject([{ note: 'Which village?' }]);
    });

    it('still counts as one that was made here when the server put it aside', async () => {
        const f = await Field.ready((s) => void s.addForm('form-1', keeping(3, true)));
        const first = await f.record();
        await f.sync();
        f.server.addForm('form-1', keeping(1, true));
        await f.sync();
        f.world.now += 1000;
        f.server.quarantine = () => 'late';
        await f.record({ corrects: first.id });
        await f.sync();
        const before = await summary(f, first.id);
        expect(before).toMatchObject({ corrected: true, mayCorrect: true });
        // The copy of the correction goes before that of the record.
        f.world.now += 1.5 * day;
        await f.reopen({ unlock: true });
        await f.sync();
        expect(await f.states()).toEqual(['sent']);
        expect(await summary(f, first.id)).toMatchObject({ corrected: true, mayCorrect: true });
    });

    it('does not count as a correction because a clock was wrong that day', async () => {
        const f = await Field.ready((s) => void s.addForm('form-1', keeping(3)));
        const first = await f.record();
        await f.sync();
        // Finished by a clock that was two days ahead.
        await f.do(() =>
            f.vault.db.write(['records'], async (tx) => {
                const row = (await tx.objectStore('records').get(first.id))!;
                await tx.objectStore('records').put({ ...row, finalAt: row.finalAt + 2 * day });
            }),
        );
        f.world.now += day;
        await f.reopen({ unlock: true });
        f.server.review(first.instance, 'has_issues', { may_edit: true });
        await f.sync();
        const second = await f.record({ corrects: first.id });
        await f.sync();
        // The copy of the first has gone after its days, and the office asks about the second.
        f.world.now += 2.5 * day;
        await f.reopen({ unlock: true });
        await f.sync();
        expect(await f.states()).toEqual(['sent']);
        f.server.review(second.instance, 'has_issues', { may_edit: true, note: 'Which village?' });
        await f.sync();
        expect(await summary(f, second.id)).toMatchObject({ corrected: false, mayCorrect: true });
    });
});

describe('a record that was corrected on another device', () => {
    it('can be deleted here, and says that its correction is elsewhere', async () => {
        const f = await Field.ready();
        const { id, instance } = await f.record();
        await f.sync();
        f.server.records.set('uuid:t', { ...f.server.records.get(instance)!, replaces: instance });
        f.server.review('uuid:t', 'has_issues', { may_edit: true, note: 'Which village?', revision: 2 });
        await f.sync();
        expect(await summary(f, id)).toMatchObject({
            elsewhere: true,
            review: 'has_issues',
            mayCorrect: false,
            mayForget: true,
        });
        expect(await f.do(() => f.vault.records.farRequests())).toEqual([]);
        await f.do(() => f.vault.records.forget([id]));
        expect(await f.do(() => f.vault.records.farRequests())).toMatchObject([{ note: 'Which village?' }]);
    });
});

// Forms that make the ID of a record from an answer, a name for example, can give two records the same one.
describe('records of two forms with the same ID', () => {
    /** Makes a record of another form, and gives it on this device and at the office the ID of this one. */
    async function twinOf(f: Field, instance: string) {
        const twin = await f.record({ form: 'form-2' });
        await f.sync();
        await f.do(() =>
            f.vault.db.write(['records'], async (tx) => {
                const row = (await tx.objectStore('records').get(twin.id))!;
                await tx.objectStore('records').put({ ...row, instance });
            }),
        );
        f.server.delete('submission', f.server.itemOf(twin.instance));
        const [device] = f.server.devices.values();
        // It arrived later, so the server names it after the other one.
        const says = (state: string, more: object = {}) => {
            const data = { instance, form: 'form-2', state, note: '', revision: 1, may_edit: false };
            f.server.put('submission', 'z-twin', { ...data, lists: 'done', ...more }, device!.account);
        };
        says('received');
        await f.sync();
        return { id: twin.id, says };
    }
    const both = (edit: boolean) => (s: FakeServer) => {
        s.addForm('form-1', keeping(1, edit));
        s.addForm('form-2', { name: 'Another one', ...keeping(1, edit) });
    };

    it('hear each what the office says of it', async () => {
        const f = await Field.ready(both(true));
        const first = await f.record();
        await f.sync();
        const twin = await twinOf(f, first.instance);
        f.server.review(first.instance, 'has_issues', { may_edit: true, note: 'Which village?' });
        twin.says('approved');
        await f.sync();
        expect(await summary(f, first.id)).toMatchObject({ review: 'has_issues', mayCorrect: true });
        expect(await summary(f, twin.id)).toMatchObject({ review: 'approved', mayCorrect: false });
    });

    it('leave each a note when their copies go', async () => {
        const f = await Field.ready(both(true));
        const first = await f.record();
        await f.sync();
        f.world.now += 0.6 * day;
        await f.reopen({ unlock: true });
        const second = await f.record({ corrects: first.id });
        const twin = await twinOf(f, first.instance);
        f.world.now += 0.6 * day;
        await f.reopen({ unlock: true });
        await f.sync();
        await f.do(() => f.vault.records.forget([twin.id]));
        expect((await f.do(() => f.vault.records.list('sent'))).map((r) => r.id)).toEqual([second.id]);
        const notes = () => f.do(() => f.vault.db.read(['past'], (tx) => tx.objectStore('past').getAll()));
        expect((await notes()).map((n) => n.form).sort()).toEqual(['form-1', 'form-2']);
        // The office goes back to the first answers, and asks for a correction of these.
        f.server.review(first.instance, 'has_issues', { may_edit: true, note: 'Which village?' });
        await f.sync();
        expect(await summary(f, second.id)).toMatchObject({ elsewhere: false });
        // Each note goes with its own record.
        f.server.delete('submission', 'z-twin');
        await f.sync();
        expect((await notes()).map((n) => n.form)).toEqual(['form-1']);
    });

    it('do not stand in for each other when a correction leaves out the files that the server has', async () => {
        const f = await Field.ready(both(true));
        f.server.quarantine = (m) => (m.form === 'form-1' ? 'late' : undefined);
        const first = await f.record({ files: { 'a.jpg': photo } });
        await f.sync();
        f.server.review(first.instance, 'has_issues', { may_edit: true });
        await twinOf(f, first.instance);
        await f.record({ corrects: first.id });
        await f.sync();
        expect(filesSent(f.server)).toBe(1);
    });
});
