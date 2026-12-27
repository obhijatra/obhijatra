// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Correcting a record that was finished: who may, what is sent again, and what the office decided.
import { randomBytes } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { Field, noNetwork } from './field';
import type { FakeServer } from './server';

const day = 24 * 3_600_000;
const photo = randomBytes(200_000);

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
