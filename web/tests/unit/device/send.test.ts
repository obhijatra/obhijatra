// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomBytes } from 'node:crypto';
import { describe, expect, it, vi } from 'vitest';
import type { RecordProgress } from '@/device';
import type { PackageRow } from '@/device/vault/schema';
import { Field, answer, at, loseAnswer, noNetwork, times } from './field';
import { type FakeServer, TestKey, check, sha256, signedHash } from './server';
import { goodPin } from './shared/place';

const minute = 60_000;
const day = 24 * 60 * minute;
const photo = randomBytes(300_000);
const video = randomBytes(5 << 20);

const outbox = (f: Field): Promise<PackageRow[]> =>
    f.do(() => f.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll()));

const progress = (f: Field, id: string): RecordProgress | undefined => f.state.progress.get(id);

const count = (f: Field, what: string) => f.server.log.filter((l) => l.startsWith(what)).length;

/** Stops and restarts the counting of requests. */
function forgetLog(s: FakeServer): void {
    s.log.length = 0;
}

describe('finishing a record', () => {
    it('makes a package that only the server can open, and that says nothing about its content', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { id, instance } = await f.draft({
            xml: '<data><name>রহিমা</name></data>',
            files: { 'b.jpg': photo, 'a.jpg': 'small', 'unused.jpg': 'not in the record' },
        });
        const seen: number[] = [];
        await f.do(() =>
            f.engine.finalise(id, {
                files: ['b.jpg', 'a.jpg'],
                onProgress: (done, total) => seen.push(done / total),
            }),
        );
        expect(seen.at(-1)).toBe(1);
        const [p] = await outbox(f);
        const person = await f.do(() => f.vault.personRow());
        const manifest = check(p?.manifest ?? '', 'package', person.recordKey?.jwk as never);
        expect(manifest).toMatchObject({
            v: 1,
            site: f.server.id,
            kind: 'submission',
            device: person.device,
            account: person.account,
            seq: 1,
            prev: '',
            form: 'form-1',
            version: 'form-1-v1',
            instance,
            mode: 'sealed',
        });
        expect(Object.keys(manifest ?? {})).not.toContain('replaces');
        expect(JSON.stringify(manifest)).not.toMatch(/jpg|রহিমা|Rahima/);
        expect(manifest?.files).toHaveLength(2);
        expect(await f.states()).toEqual(['waiting']);

        f.direct();
        await f.sync();
        const got = f.server.records.get(instance);
        expect(got).toMatchObject({
            xml: '<data><name>রহিমা</name></data>',
            client: { app: 'web', version: '0.1.0', language: 'bn', timezone: expect.any(String) },
        });
        expect(got?.files.map((x) => [x.name, x.type, sha256(x.bytes)])).toEqual([
            ['b.jpg', 'image/jpeg', sha256(photo)],
            ['a.jpg', 'image/jpeg', sha256('small')],
        ]);
        expect(await f.states()).toEqual(['sent']);
        expect(await outbox(f)).toEqual([]);
        const sealed = await f.do(() =>
            f.vault.db.read(['sealed'], (tx) => tx.objectStore('sealed').count()),
        );
        expect(sealed).toBe(0);
    });

    it('links packages in a chain', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        // Two at the same moment, and one after a reload.
        const [a, b] = [await f.draft(), await f.draft()];
        await f.do(() => Promise.all([f.engine.finalise(a.id), f.engine.finalise(b.id)]));
        await f.reopen({ unlock: true });
        await f.record();
        const rows = (await outbox(f)).sort((x, y) => x.seq - y.seq);
        const manifests = rows.map((r) =>
            JSON.parse(Buffer.from(r.manifest.split('.')[1] ?? '', 'base64url').toString()),
        );
        expect(manifests.map((m) => m.seq)).toEqual([1, 2, 3]);
        expect(manifests.map((m) => m.prev)).toEqual([
            '',
            signedHash(rows[0]?.manifest ?? ''),
            signedHash(rows[1]?.manifest ?? ''),
        ]);
        f.direct();
        await f.sync();
        const [device] = f.server.devices.values();
        expect(device?.seqs).toEqual([1, 2, 3]);
    });

    it('is refused when something is missing, and the draft stays', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.addForm('secret');
            s.addForm('later');
        });
        const { id } = await f.draft();
        const [secret, later] = [await f.draft({ form: 'secret' }), await f.draft({ form: 'later' })];
        f.server.addForm('secret', { encryption: { mode: 'e2ee', recipients: ['age1classic'] } });
        f.server.addForm('later', { encryption: { mode: 'sealed-2', recipients: [f.server.recipient] } });
        await f.sync();
        await expect(f.do(() => f.engine.finalise(id, { files: ['gone.jpg'] }))).rejects.toMatchObject({
            code: 'file_missing',
        });
        await expect(f.do(() => f.engine.finalise('unknown'))).rejects.toMatchObject({ code: 'not_found' });
        // An end-to-end form without keys must never be sealed to the server instead.
        await expect(f.do(() => f.engine.finalise(secret.id))).rejects.toMatchObject({
            code: 'form_not_ready',
        });
        // Nor is a way of sealing guessed that only a later app knows.
        await expect(f.do(() => f.engine.finalise(later.id))).rejects.toMatchObject({
            code: 'update_needed',
        });
        // Nobody fills in a form for nothing.
        await expect(f.draft({ form: 'secret' })).rejects.toMatchObject({ code: 'form_not_ready' });
        await expect(f.draft({ form: 'later' })).rejects.toMatchObject({ code: 'update_needed' });
        await f.do(() => f.engine.finalise(id));
        await expect(f.do(() => f.engine.finalise(id))).rejects.toMatchObject({ code: 'not_a_draft' });
        await expect(f.do(() => f.vault.records.discard(id))).rejects.toMatchObject({ code: 'not_a_draft' });
        expect((await f.states()).sort()).toContain('draft');
        const orphans = await f.do(async () => {
            const keys = await f.vault.db.read(['sealed'], (tx) => tx.objectStore('sealed').getAllKeys());
            const known = await f.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAllKeys());
            return keys.filter(([k]) => !known.includes(k));
        });
        expect(orphans).toEqual([]);
    });

    /** A draft as a page leaves it: with the photo of a question that does not apply at the moment. */
    const unfinished = async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const files = { 'child.jpg': photo, 'video.mp4': video };
        const r = await f.draft({ xml: draftText, files });
        const answers = { xml: finishedText, title: 'Karim' };
        const kept = async () => {
            const { xml, title, summary } = await f.do(() => f.vault.records.open(r.id));
            const names = (await f.do(() => f.vault.files.list(r.id))).map((x) => x.name);
            return { xml, title, state: summary.state, names };
        };
        return { f, ...r, answers, kept };
    };
    const draftText = '<data><name>Draft</name><child>child.jpg</child></data>';
    const finishedText = '<data><name>Finished</name></data>';

    it('keeps the finished answers here and nothing else, whatever a page saves meanwhile', async () => {
        const { f, id, instance, answers, kept } = await unfinished();
        const late: Promise<unknown>[] = [];
        const { records } = f.vault;
        const save = () => records.save(id, { xml: draftText, title: 'Draft' }).catch((e: unknown) => e);
        const onProgress = () => {
            if (late.length < 3) late.push(save());
        };
        await f.do(() => f.engine.finalise(id, { answers, files: ['video.mp4'], onProgress }));
        late.push(f.do(save));
        expect((await Promise.all(late)).at(-1)).toMatchObject({ code: 'not_a_draft' });
        const now = { xml: finishedText, title: 'Karim', state: 'waiting', names: ['video.mp4'] };
        expect(await kept()).toEqual(now);
        f.direct();
        await f.sync();
        expect(f.server.records.get(instance)?.xml).toBe(finishedText);
        // An order to send again compares what both have.
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        expect(await kept()).toEqual({ ...now, state: 'sent' });
        expect(f.server.records.get(instance)?.xml).toBe(finishedText);
    }, 20_000);

    it('also keeps what was sealed when no other answers were given', async () => {
        const { f, id, kept } = await unfinished();
        let late: Promise<void> | undefined;
        const onProgress = () => {
            late ??= f.vault.records.save(id, { xml: '<data>late</data>', title: 'Late' });
        };
        await f.do(() => f.engine.finalise(id, { onProgress }));
        await late;
        expect(await kept()).toMatchObject({ xml: draftText, title: 'Rahima', state: 'waiting' });
    }, 20_000);

    it('leaves the draft with all its photos when there is no room, or the app is closed', async () => {
        const { f, id, answers, kept } = await unfinished();
        const before = await kept();
        const finish = () => f.engine.finalise(id, { answers, files: ['video.mp4'] });
        let writes = 0;
        f.tab.full = () => ++writes === 3;
        await expect(f.do(finish)).rejects.toMatchObject({ code: 'storage_full' });
        expect(await kept()).toEqual(before);
        f.tab.full = () => false;
        // The transaction that ends it writes the answers, the package and the record.
        for (let back = 1; ; back++) {
            let left = writes + 20 - back;
            f.tab.full = () => --left === 0;
            const done = await f.do(() =>
                finish().then(
                    () => true,
                    () => false,
                ),
            );
            f.tab.full = () => false;
            if (done) break;
            expect(await kept()).toEqual(before);
        }
        expect(await kept()).toMatchObject({ xml: finishedText, state: 'waiting' });
    }, 30_000);

    it('fails, and keeps the draft, when a page takes a photo away that is being sealed', async () => {
        const { f, id, answers, kept } = await unfinished();
        const files = await f.do(() => f.vault.files.list(id));
        const gone = files.filter((x) => x.name === 'video.mp4').map((x) => x.id);
        let late: Promise<void> | undefined;
        const onProgress = (done: number, total: number) => {
            if (done === total) late ??= f.vault.records.save(id, { xml: draftText, title: 'Draft' }, gone);
        };
        const finish = f.do(() => f.engine.finalise(id, { answers, files: ['video.mp4'], onProgress }));
        await expect(finish).rejects.toMatchObject({ code: 'file_missing' });
        await late;
        expect(await kept()).toEqual({
            xml: draftText,
            title: 'Draft',
            state: 'draft',
            names: ['child.jpg'],
        });
        expect(await f.do(() => f.vault.db.read(['sealed'], (tx) => tx.objectStore('sealed').count()))).toBe(
            0,
        );
    }, 20_000);

    it('lets nobody take a photo out of a finished record', async () => {
        const { f, id, answers } = await unfinished();
        const files = await f.do(() => f.vault.files.list(id));
        const ids = files.map((x) => x.id);
        await f.do(() => f.engine.finalise(id, { answers, files: ['video.mp4'] }));
        const save = f.do(() => f.vault.records.save(id, { xml: draftText, title: '' }, ids));
        await expect(save).rejects.toMatchObject({ code: 'not_a_draft' });
        expect((await f.do(() => f.vault.files.list(id))).map((x) => x.name)).toEqual(['video.mp4']);
    }, 20_000);

    it('refuses answers that are larger than the server takes', async () => {
        const f = await Field.ready();
        const { id } = await f.draft({ xml: 'x'.repeat(21 << 20) });
        await expect(f.do(() => f.engine.finalise(id))).rejects.toMatchObject({ code: 'record_too_large' });
        expect(await f.states()).toEqual(['draft']);
    }, 20_000);
});

describe('a form that works out the ID of its records', () => {
    const named = (id: string, before = '') =>
        `<data><name>Asha</name><meta><instanceID>${id}</instanceID>${before && `<deprecatedID>${before}</deprecatedID>`}</meta></data>`;

    it('sends them under the ID that they have at the end', async () => {
        const f = await Field.ready();
        const finish = async (xml: string, more: Parameters<Field['draft']>[0] = {}) => {
            const { id } = await f.draft({ ...more, xml: named('uuid:at-first') });
            await f.do(() => f.engine.finalise(id, { answers: { xml, title: 'Asha' } }));
            await f.sync();
            return id;
        };
        const first = await finish(named('uuid:asha'));
        const second = await finish(named('uuid:asha-2', 'uuid:asha'), { corrects: first });
        expect(f.server.stored).toEqual(['uuid:asha', 'uuid:asha-2']);
        const { summary } = await f.do(() => f.vault.records.open(second));
        expect(summary).toMatchObject({ replaces: 'uuid:asha', state: 'sent', reason: '' });
        // The office names it so when it asks for a correction.
        f.server.review('uuid:asha-2', 'has_issues', { note: 'Which Asha?', may_edit: true });
        await f.sync();
        const asked = await f.do(() => f.vault.records.list('sent'));
        expect(asked.find((r) => r.id === second)).toMatchObject({ note: 'Which Asha?', mayCorrect: true });
    });

    it('takes a correction for that of its own record when two have the same ID', async () => {
        const f = await Field.ready();
        const finish = async (more: Parameters<Field['draft']>[0] = {}, id = 'uuid:asha') => {
            const made = await f.record({ ...more, xml: named(id, more.corrects && 'uuid:asha') });
            await f.sync();
            return made.id;
        };
        const first = await finish();
        const other = await finish();
        await finish({ corrects: first }, 'uuid:asha-2');
        const { records } = f.vault;
        const all = await f.do(() => records.list('final', 'sent'));
        const corrected = (id: string) => all.find((r) => r.id === id)?.corrected;
        expect([corrected(first), corrected(other)]).toEqual([true, false]);
    });
});

describe('the time of finishing', () => {
    const told = (f: Field) =>
        [...f.server.packages.values()].map(({ payload }) => ({ of: payload.instance, iat: payload.iat }));

    it('stays the same when a record is sent again, sealed again or signed again', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            const encryption = { mode: 'e2ee', recipients: [s.recipient] };
            s.addForm('secret', { xml_form_id: 'secret', encryption });
        });
        await f.accept('secret');
        const records = [];
        for (const form of ['form-1', 'secret']) {
            await f.world.pass(minute);
            records.push({ ...(await f.record({ form })), at: f.world.now });
        }
        const sent = records.map((r) => ({ of: r.instance, iat: expect.closeTo(r.at, -4) }));
        await f.sync();
        f.world.now += day;
        await f.reopen({ unlock: true });
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        // The one that nobody else can read goes as the package it was.
        expect(told(f)).toEqual([...sent, sent[0]]);

        // The server was restored, and the device has a new ID.
        const old = f.person;
        f.server.restore({ forms: true });
        await f.sync();
        await f.join();
        await f.do(async () => {
            await f.device.openEarlier(old, goodPin);
            await f.device.bringOver(old, f.person);
        });
        await f.world.pass(minute);
        const byInstance = (a: { of: unknown }, b: { of: unknown }) => (`${a.of}` < `${b.of}` ? -1 : 1);
        expect(told(f).sort(byInstance)).toEqual([...sent].sort(byInstance));
    }, 20_000);

    it('stays the same for a record that waited while the server lost the device', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { id, instance } = await f.record();
        const { finalAt } = (await f.do(() => f.vault.records.open(id))).summary;
        f.world.now += 3 * 60 * minute;
        f.direct();
        f.server.restore({ forms: true });
        await f.sync();
        const old = f.person;
        await f.join();
        await f.do(() => f.device.bringOver(old, f.person, { withoutPin: true }));
        await f.world.pass(minute);
        expect(told(f)).toEqual([{ of: instance, iat: finalAt }]);
    }, 20_000);

    it('is told to the administrators for a record that was refused and sealed again', async () => {
        const f = await Field.ready();
        f.server.reject = () => 'too_large';
        const { id, instance } = await f.record();
        const { finalAt } = (await f.do(() => f.vault.records.open(id))).summary;
        await f.sync();
        f.world.now += 5 * 60 * minute;
        f.server.reject = () => undefined;
        f.server.fail = () => 'busy';
        await f.do(() => f.vault.unlock(goodPin));
        await f.do(() => f.engine.retry(id));
        await f.sync();
        const [device] = f.server.devices.values();
        expect(device?.checkins.at(-1)).toMatchObject({ unsent: 1, oldest_unsent: finalAt });
        f.server.fail = () => undefined;
        await f.sync();
        expect(told(f).map((t) => t.iat)).toEqual([finalAt, finalAt]);
        expect(f.server.records.has(instance)).toBe(true);
    });
});

describe('a server that takes no records now,', () => {
    const noRoom = () => async () => answer(503, { code: 'busy' }, { 'Retry-After': '600' });

    it.each([
        ['no room for them', at('POST', '/packages', noRoom)],
        ['no room for their files', at('PATCH', '/packages/', noRoom)],
        ['a fault of its own', at('POST', '/packages', () => async () => answer(500))],
    ])('because of %s still gives news and orders, and hears what waits', async (_, change) => {
        const f = await Field.ready();
        await f.reopen({ unlock: false });
        await f.world.pass(minute);
        f.between(change);
        await f.do(() => f.vault.unlock(goodPin));
        await f.record({ files: { 'photo.jpg': photo } });
        f.server.addForm('form-2');
        forgetLog(f.server);
        await f.world.pass(minute);
        const [device] = f.server.devices.values();
        expect(device?.checkins.at(-1)).toMatchObject({ unsent: 1 });
        // Faults of the server also make the connection look worse for a while.
        await f.world.pass(12 * minute);
        expect(await f.do(() => f.vault.library.forms())).toHaveLength(2);
        expect(f.state).toMatchObject({ unsent: 1, error: expect.stringMatching(/^(busy|server_error)$/) });
        expect(f.state.nextTry).toBeGreaterThan(f.world.now);

        f.server.order('c-1', { type: 'wipe', records: 'drop' });
        await f.world.pass(12 * minute);
        expect(await f.do(() => f.device.people())).toEqual([]);
    });

    it('gets them when it can take them again, and the state is that of a success', async () => {
        const f = await Field.ready();
        f.between(at('POST', '/packages', times(2, noRoom)));
        const { instance } = await f.record();
        await f.world.pass(11 * minute);
        expect(f.server.records.has(instance)).toBe(false);
        expect(f.state.error).toBe('busy');
        const before = f.state.lastSync;
        await f.world.pass(12 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state).toMatchObject({ error: null, unsent: 0, nextTry: 0 });
        expect(f.state.lastSync).toBeGreaterThan(before);
    });

    it('for hours is still a server that was reached: the device does not have to stay closed', async () => {
        const f = await Field.ready();
        f.between(at('POST', '/packages', noRoom));
        await f.record();
        const before = f.state.lastSync;
        await f.world.pass(3 * 60 * minute);
        expect(f.state).toMatchObject({ unsent: 1, error: 'busy', lastSync: before });
        expect(f.state.lastContact - before).toBeGreaterThan(60 * minute);
    });

    it('but only of one package, gets the files of all the others', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const files = { 'photo.jpg': photo };
        const all = [await f.record({ files }), await f.record({ files }), await f.record({ files })];
        const [first] = (await outbox(f)).sort((a, b) => a.seq - b.seq);
        f.direct();
        const tooMany = () => async () => answer(429, { code: 'too_many_open' }, { 'Retry-After': '600' });
        f.between(at('PATCH', `/packages/${first?.id}/`, tooMany));
        await f.sync();
        expect([...f.server.records.keys()].sort()).toEqual(
            all
                .slice(1)
                .map((r) => r.instance)
                .sort(),
        );
        expect(progress(f, all[0]?.id ?? '')).toMatchObject({ state: 'waiting', reason: 'too_many_open' });
        expect(f.state).toMatchObject({ unsent: 1, error: 'busy' });
        f.direct();
        await f.world.pass(20 * minute);
        expect(f.server.records.size).toBe(3);
    }, 20_000);
});

describe('sending', () => {
    it('sends a record as soon as it is finished', async () => {
        const f = await Field.ready();
        await f.world.pass(minute);
        const states = new Set<string>();
        f.engine.subscribe((s) => s.progress.forEach((p) => states.add(p.state)));
        const { instance } = await f.record({ files: { 'photo.jpg': photo } });
        await f.world.quiet();
        await f.world.pass(5000);
        expect(f.server.records.has(instance)).toBe(true);
        expect([...states]).toEqual(['waiting', 'sending']);
        expect(f.state).toMatchObject({ unsent: 0, error: null });
    });

    it('sends many small records in few requests', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        for (let i = 0; i < 60; i++) await f.record();
        f.direct();
        forgetLog(f.server);
        expect(f.state.unsent).toBe(60);
        await f.sync();
        expect(f.server.records.size).toBe(60);
        // The first requests stay small until the speed is known.
        expect(count(f, 'POST /osp/v1/packages')).toBeLessThan(5);
        expect(f.state.unsent).toBe(0);
    }, 20_000);

    it('uploads files and large answers in pieces, and goes on where it stopped', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const xml = `<data>${randomBytes(500_000).toString('base64')}</data>`;
        const { id, instance } = await f.record({ xml, files: { 'video.mp4': video, 'photo.jpg': photo } });
        f.direct();
        let patches = 0;
        let bytes = 0;
        const breaks = at('PATCH', '/packages/', (next) => (tab, url, init) => {
            bytes += (init.body as Uint8Array).length;
            return (++patches % 4 === 0 ? noNetwork : next)(tab, url, init);
        });
        f.between(breaks);
        await f.sync();
        expect(f.state.error).toBe('no_connection');
        const p = progress(f, id);
        expect(p).toMatchObject({ state: 'waiting' });
        expect(p?.sent).toBeGreaterThan(500_000);
        expect(p?.size).toBeGreaterThan(video.length + photo.length);
        // The app is closed. What the server has does not go up again.
        await f.reopen({ unlock: false });
        expect(progress(f, id)?.sent).toBe(p?.sent);
        for (let i = 0; i < 60 && !f.server.records.has(instance); i++) await f.sync();
        const got = f.server.records.get(instance);
        expect(got?.xml).toBe(xml);
        expect(got?.files.map((x) => sha256(x.bytes))).toEqual([sha256(photo), sha256(video)]);
        // One of four pieces was lost, and nothing else went twice.
        expect(bytes).toBeLessThan((p?.size ?? 0) * 1.4);
        expect(f.server.stored).toEqual([instance]);
    }, 20_000);

    it('goes on from where the server says after an answer was lost', async () => {
        const f = await Field.ready();
        const { instance } = await f.draft({ files: { 'video.mp4': video } }).then(async (r) => {
            f.world.network = noNetwork;
            await f.do(() => f.engine.finalise(r.id));
            return r;
        });
        f.direct();
        const offsets: string[] = [];
        f.between(
            at('PATCH', '/packages/', (next) => {
                const unlucky = times(1, loseAnswer)(next);
                return (tab, url, init) => {
                    offsets.push(new Headers(init.headers).get('Upload-Offset') ?? '');
                    return unlucky(tab, url, init);
                };
            }),
        );
        await f.sync();
        await f.sync();
        expect(offsets.slice(0, 2)).toEqual(['0', '262144']);
        expect(f.server.records.has(instance)).toBe(true);
        // The same with a wrong offset: the server forgot the pieces it had.
        const second = await f.draft({ files: { 'video.mp4': video } });
        await f.do(() => f.engine.finalise(second.id));
        f.between(
            at(
                'PATCH',
                '/packages/',
                times(3, (next) => async (...args) => {
                    const reply = await next(...args);
                    for (const p of f.server.packages.values()) {
                        if (p.receipt) continue;
                        for (const b of p.blobs.values())
                            if (b.bytes.length < b.size) b.bytes = Buffer.alloc(0);
                    }
                    return reply;
                }),
            ),
        );
        for (let i = 0; i < 5; i++) await f.sync();
        expect(f.server.records.has(second.instance)).toBe(true);
    }, 20_000);

    it('believes only a receipt of the pinned server for exactly this package', async () => {
        const f = await Field.ready();
        const { id, instance } = await f.record();
        const stranger = TestKey.make();
        const change = (what: (receipt: Record<string, unknown>) => string) =>
            at('POST', '/packages', (next) => async (...args) => {
                const body = (await (await next(...args)).json()) as { results: { receipt: string }[] };
                for (const r of body.results) {
                    const payload = JSON.parse(
                        Buffer.from(r.receipt.split('.')[1] ?? '', 'base64url').toString(),
                    );
                    r.receipt = what(payload);
                }
                return answer(200, body);
            });
        for (const wrong of [
            (r: object) => stranger.sign('receipt', r),
            (r: object) => f.server.key.sign('page', r),
            (r: object) => f.server.key.sign('receipt', { ...r, manifest: 'a'.repeat(64) }),
            (r: object) => f.server.key.sign('receipt', { ...r, package: 'another' }),
            (r: object) => f.server.key.sign('receipt', { ...r, site: 'another' }),
            (r: object) => f.server.key.sign('receipt', { ...r, status: 'lost' }),
            () => '',
        ]) {
            f.direct();
            f.between(change(wrong as never));
            await f.sync();
            expect(f.state).toMatchObject({ unsent: 1, error: 'bad_receipt' });
            expect(progress(f, id)).toMatchObject({ state: 'waiting', reason: 'bad_receipt' });
            expect(await f.states()).toEqual(['waiting']);
        }
        f.direct();
        await f.sync();
        expect(await f.states()).toEqual(['sent']);
        expect(f.server.stored).toEqual([instance]);
    });

    it('keeps a refused record, says why, and can send it again', async () => {
        const f = await Field.ready();
        f.server.reject = () => 'too_large';
        const { id, instance } = await f.record({ files: { 'a.jpg': 'a' } });
        await f.sync();
        expect(f.state).toMatchObject({ unsent: 1, attention: 1 });
        expect(progress(f, id)).toMatchObject({ state: 'attention', reason: 'too_large' });
        const [record] = await f.do(() => f.vault.records.list('final'));
        expect(record).toMatchObject({ state: 'attention', reason: 'too_large' });
        // It is final: the app does not try again by itself.
        forgetLog(f.server);
        await f.sync();
        await f.world.pass(20 * minute);
        expect(count(f, 'POST /osp/v1/packages')).toBe(0);
        await f.do(() => f.vault.unlock(goodPin));

        f.server.reject = () => undefined;
        await f.do(() => f.engine.retry(id));
        await f.sync();
        expect(f.server.records.get(instance)?.files.length).toBe(1);
        expect(await f.states()).toEqual(['sent']);
        const [device] = f.server.devices.values();
        expect(device?.seqs).toEqual([1, 2]);
    });

    it('shows why a record that was sent is looked at by a person', async () => {
        const f = await Field.ready();
        f.server.quarantine = () => 'lost access';
        await f.record();
        await f.sync();
        const [record] = await f.do(() => f.vault.records.list('sent'));
        expect(record).toMatchObject({ state: 'sent', reason: 'lost access' });
    });

    it('sends a correction after the record that it corrects', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const first = await f.record({ files: { 'a.jpg': 'the photo' } });
        const second = await f.record({ corrects: first.id, xml: '<data>better</data>' });
        const third = await f.record({ corrects: second.id, xml: '<data>best</data>' });
        f.direct();
        // The first try of the first record goes wrong; the corrections must wait for it.
        const order: string[] = [];
        f.server.quarantine = (m) => void order.push(m.instance as string);
        f.between(
            at(
                'POST',
                '/packages',
                times(1, () => async () => answer(400, { code: 'odd' })),
            ),
        );
        await f.sync();
        await f.sync();
        expect(order).toEqual([first.instance, second.instance, third.instance]);
        expect(f.server.records.get(third.instance)).toMatchObject({ replaces: second.instance });
        expect(f.server.records.get(second.instance)?.files[0]?.bytes.toString()).toBe('the photo');
    });

    it('does not let one record that the server cannot take hold up the others', async () => {
        for (const reply of [answer(400, { code: 'odd' }), answer(500, 'out of order')]) {
            const f = await Field.ready();
            f.world.network = noNetwork;
            const records = [];
            for (let i = 0; i < 6; i++) records.push(await f.record());
            const poison = records[2] as (typeof records)[0];
            f.direct();
            f.between(
                at('POST', '/packages', (next) => (tab, url, init) => {
                    const { packages } = JSON.parse(Buffer.from(init.body as Uint8Array).toString()) as {
                        packages: { manifest: string }[];
                    };
                    const names = packages.map((p) =>
                        Buffer.from(p.manifest.split('.')[1] ?? '', 'base64url').toString(),
                    );
                    if (names.some((n) => n.includes(poison.instance))) return Promise.resolve(reply.clone());
                    return next(tab, url, init);
                }),
            );
            // By itself, with growing waits.
            await f.reopen({ unlock: false });
            await f.world.pass(12 * minute);
            expect(f.server.records.size).toBe(5);
            expect(f.state.unsent).toBe(1);
            expect(progress(f, poison.id)?.reason).toBe(reply.status === 400 ? 'odd' : 'server_error');
            f.direct();
            await f.sync();
            expect(f.server.records.size).toBe(6);
        }
    }, 60_000);

    it('sends a record later that the server could not deal with, and the others now', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const [first, second] = [await f.record(), await f.record()];
        f.server.fail = (m) => (m.instance === first.instance ? 'busy' : undefined);
        f.direct();
        await f.sync();
        expect(progress(f, first.id)).toMatchObject({ state: 'waiting', reason: 'busy' });
        expect(f.server.stored).toEqual([second.instance]);
        forgetLog(f.server);
        await f.world.pass(10_000);
        expect(count(f, 'POST /osp/v1/packages')).toBe(0);
        f.server.fail = () => undefined;
        await f.world.pass(minute);
        expect(f.server.stored).toEqual([second.instance, first.instance]);
        expect(f.state).toMatchObject({ unsent: 0, attention: 0 });
    });

    it('recognises a login page and does not take it for the server', async () => {
        const f = await Field.ready();
        f.world.network = async () => answer(200, '<html>Please sign in</html>');
        const { instance } = await f.record();
        await f.world.pass(20 * minute);
        expect(f.state).toMatchObject({ connection: 'offline', unsent: 1 });
        await f.sync();
        expect(f.state.error).toBe('server_error');
        f.direct();
        // Failures count for ten minutes.
        await f.world.pass(11 * minute);
        expect(f.server.records.has(instance)).toBe(true);
    });
});

describe('when it is sent', () => {
    it('waits longer after every failure, and begins anew when the person asks', async () => {
        const f = await Field.ready();
        const tries: number[] = [];
        const { id } = await (async () => {
            f.world.network = noNetwork;
            return f.record();
        })();
        f.direct();
        // The connection check works, but the server cannot store anything.
        f.between(
            at('POST', '/packages', () => async () => {
                tries.push(f.world.now);
                return answer(500);
            }),
        );
        await f.reopen({ unlock: false });
        await f.world.pass(60 * minute);
        const gaps = tries.slice(1).map((t, i) => Math.round((t - (tries[i] as number)) / 1000));
        expect(gaps.length).toBeGreaterThan(3);
        expect(gaps.length).toBeLessThan(12);
        for (const [i, gap] of gaps.entries())
            if (i > 0) expect(gap).toBeGreaterThanOrEqual((gaps[i - 1] as number) - 1);
        expect(f.state).toMatchObject({ error: 'server_error', unsent: 1 });
        expect(f.state.nextTry).toBeGreaterThan(f.world.now);
        expect(progress(f, id)?.nextAt).toBeGreaterThan(f.world.now);
        const before = tries.length;
        await f.sync();
        expect(tries.length).toBe(before + 1);
        f.direct();
        await f.sync();
        expect(f.state).toMatchObject({ error: null, unsent: 0, nextTry: 0 });
    });

    it('waits as long as the server asks', async () => {
        const f = await Field.ready();
        let tries = 0;
        f.between(
            at('POST', '/packages', () => async () => {
                tries++;
                return answer(503, {}, { 'Retry-After': '1200' });
            }),
        );
        await f.record();
        await f.world.quiet();
        await f.world.pass(5000);
        expect([tries, f.state.error]).toEqual([1, 'busy']);
        await f.world.pass(18 * minute);
        expect(tries).toBe(1);
        await f.world.pass(5 * minute);
        expect(tries).toBe(2);
    });

    it('sends nothing without a network, and everything as soon as there is one', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        f.world.networkChanged({ offline: true });
        const { instance } = await f.record();
        await f.world.pass(30 * minute);
        expect(f.state).toMatchObject({ connection: 'offline', unsent: 1 });
        f.direct();
        f.world.networkChanged();
        await f.world.pass(10_000);
        expect(f.server.records.has(instance)).toBe(true);
    });

    it('sends answers and small files on a fair connection, and a large file bit by bit', async () => {
        const f = await Field.ready();
        await f.world.pass(20 * minute);
        await f.reopen({ unlock: true });
        await f.world.pass(5000);
        expect(f.state.connection).toBe('fair');
        const sent = new Map<string, { at: number; size: number }[]>();
        f.between(
            at('PATCH', '/packages/', (next) => async (tab, url, init) => {
                const pieces = sent.get(url) ?? [];
                sent.set(url, [...pieces, { at: f.world.now, size: (init.body as Uint8Array).length }]);
                await f.world.slowly(tab, 12_000); // about 175 kbit/s
                return next(tab, url, init);
            }),
        );
        const large = await f.record({ files: { 'video.mp4': video } });
        const small = await f.record({ files: { 'photo.jpg': photo } });
        await f.world.pass(3 * minute);
        expect(f.server.records.has(small.instance)).toBe(true);
        expect(f.server.records.has(large.instance)).toBe(false);
        expect(f.state.connection).toBe('fair');
        const pieces = [...sent.values()].find((p) => p.length > 3) ?? [];
        expect(pieces.length).toBeGreaterThan(3);
        for (const [i, p] of pieces.entries()) {
            // What this line carries in ten seconds, and never more than 256 KiB.
            expect(p.size).toBeGreaterThan(128 << 10);
            expect(p.size).toBeLessThanOrEqual(256 << 10);
            if (i > 0) expect(p.at - (pieces[i - 1]?.at as number)).toBeGreaterThanOrEqual(30_000);
        }
        // "Send now" does not wait.
        await f.sync();
        expect(f.server.records.has(large.instance)).toBe(true);
    }, 30_000);

    it('sends by itself only what the form lets it', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', {
                settings: { auto_send: false, keep_sent_days: 30, allow_edit_sent: false },
            });
        });
        await f.record();
        await f.world.pass(30 * minute);
        expect([f.server.records.size, f.state.unsent]).toEqual([0, 1]);
        await f.sync();
        expect(f.server.records.size).toBe(1);
    });

    it('goes by what the form says when a record is finished, whatever its version said before', async () => {
        const f = await Field.ready();
        const { id } = await f.draft();
        f.world.now += minute;
        const settings = { auto_send: false, keep_sent_days: 2, allow_edit_sent: false };
        f.server.addForm('form-1', { version_id: 'form-1-v2', settings }, '<h:html>the second</h:html>');
        await f.sync();
        await f.do(() => f.engine.finalise(id));
        await f.world.pass(5 * minute);
        expect([f.server.records.size, progress(f, id)?.byHand]).toEqual([0, true]);
        await f.sync();
        expect(await f.states()).toEqual(['sent']);
        f.world.now += 3 * day;
        await f.reopen({ unlock: true });
        await f.world.pass(1000);
        expect(await f.states()).toEqual([]);
    });

    it('sends a record again by itself that the server asks for, also of a form that waits for the person', async () => {
        const settings = { auto_send: false, keep_sent_days: 30, allow_edit_sent: false };
        const f = await Field.ready((s) => void s.addForm('form-1', { settings }));
        await f.record();
        await f.sync();
        expect(f.server.packages.size).toBe(1);
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.world.pass(20 * minute);
        await f.do(() => f.vault.unlock(goodPin));
        f.tab.act('shown');
        await f.world.pass(minute);
        expect(f.server.packages.size).toBe(2);
        expect(await f.states()).toEqual(['sent']);
    });

    it('keeps files over 1 MiB for Wi-Fi when the administrator wants that', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.describe({ media_network: 'wifi' });
        });
        f.world.networkChanged({ offline: false, metered: true });
        const withPhoto = await f.record({ files: { 'photo.jpg': photo } });
        const withVideo = await f.record({ files: { 'video.mp4': video } });
        await f.world.pass(30 * minute);
        expect(f.server.records.has(withPhoto.instance)).toBe(true);
        expect(f.server.records.has(withVideo.instance)).toBe(false);
        // Also not with "Send now", unless the person says so.
        await f.do(() => f.engine.sendNow());
        expect(f.server.records.has(withVideo.instance)).toBe(false);
        f.world.networkChanged({ offline: false, metered: false });
        await f.world.pass(20 * minute);
        expect(f.server.records.has(withVideo.instance)).toBe(true);
    }, 20_000);

    it('says of each record whether only large files of it are left, and whether these wait for Wi-Fi', async () => {
        const f = await Field.ready();
        const progress = (id: string) => f.state.progress.get(id);
        f.world.networkChanged({ offline: false, metered: true });
        f.world.network = noNetwork;
        const withPhoto = await f.record({ files: { 'photo.jpg': photo } });
        const withVideo = await f.record({ files: { 'video.mp4': video } });
        // Nothing of either is there yet, so neither waits for its files alone.
        expect(progress(withPhoto.id)?.largeOnly).toBe(false);
        expect(progress(withVideo.id)?.largeOnly).toBe(false);
        expect(f.state.filesHeld).toBe(false);
        await f.do(() => f.vault.setWifiOnly(true));
        await f.world.quiet();
        expect(f.state.filesHeld).toBe(true);
        f.direct();
        f.between(at('PATCH', '/packages/', () => async () => answer(500)));
        await f.do(() => f.engine.sendNow());
        expect(progress(withPhoto.id)?.largeOnly).toBe(false);
        expect(progress(withVideo.id)?.largeOnly).toBe(true);
        // Not while the person has them sent all the same.
        let during: boolean | undefined;
        f.between(
            at('PATCH', '/packages/', () => async () => {
                during ??= f.state.filesHeld;
                return answer(500);
            }),
        );
        await f.sync();
        expect(during).toBe(false);
        expect(f.state.filesHeld).toBe(true);
        f.world.networkChanged({ offline: false, metered: false });
        await f.world.quiet();
        expect(f.state.filesHeld).toBe(false);
    }, 20_000);

    it('says of forms whether only large files of them are missing', async () => {
        const f = await Field.ready();
        f.world.networkChanged({ offline: false, metered: true });
        await f.do(() => f.vault.setWifiOnly(true));
        const file = (name: string, size: number) => ({
            name,
            type: 'image/jpeg',
            ...f.server.addFile(Buffer.alloc(size, name)),
        });
        f.server.addForm('form-2', { attachments: [file('a.jpg', 5000), file('film.mp4', 1_200_000)] });
        f.between(at('GET', '/blobs/', () => noNetwork));
        const form = () => f.do(() => f.vault.library.form('form-2'));
        await f.do(() => f.engine.sendNow());
        expect(f.state).toMatchObject({ formFilesMissing: 2, formFilesLarge: false });
        expect(await form()).toMatchObject({ ready: null, largeOnly: false });
        f.direct();
        await f.do(() => f.engine.sendNow());
        expect(f.state).toMatchObject({ formFilesMissing: 1, formFilesLarge: true, filesHeld: true });
        expect(await form()).toMatchObject({ ready: null, missing: 1_200_000, largeOnly: true });
        await f.sync();
        expect(f.state).toMatchObject({ formFilesMissing: 0, formFilesLarge: false });
        expect(await form()).toMatchObject({ ready: 'form-2-v1', missing: 0, largeOnly: false });
    }, 20_000);

    it('keeps files over 1 MiB for Wi-Fi when the person wants that, also while locked', async () => {
        const f = await Field.ready();
        f.world.networkChanged({ offline: false, metered: true });
        await f.vault.setWifiOnly(true);
        const { instance } = await f.record({ files: { 'video.mp4': video } });
        await f.reopen({ unlock: false });
        await f.world.pass(30 * minute);
        expect(f.server.records.has(instance)).toBe(false);
        await f.vault.setWifiOnly(false);
        await f.world.pass(20 * minute);
        expect(f.server.records.has(instance)).toBe(true);
    }, 20_000);

    it('stops a large file in the middle when the network becomes one that costs money', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.describe({ media_network: 'wifi' });
        });
        f.world.network = noNetwork;
        f.world.networkChanged({ offline: false, metered: false });
        const { instance } = await f.record({ files: { 'video.mp4': video } });
        f.direct();
        let pieces = 0;
        f.between(
            at('PATCH', '/packages/', (next) => (...args) => {
                if (++pieces === 2) f.world.networkChanged({ offline: false, metered: true });
                return next(...args);
            }),
        );
        // The person asked for it, but not over mobile data.
        await f.do(() => f.engine.sendNow());
        await f.world.pass(30 * minute);
        expect([pieces, f.server.records.has(instance)]).toEqual([2, false]);
        f.world.networkChanged({ offline: false, metered: false });
        await f.world.pass(20 * minute);
        expect(f.server.records.has(instance)).toBe(true);
    }, 20_000);

    it('keeps to the rule about Wi-Fi from the moment it comes, or the person makes it', async () => {
        const f = await Field.ready();
        f.world.networkChanged({ offline: false, metered: true });
        const film = () => ({
            name: 'film.mp4',
            type: 'video/mp4',
            ...f.server.addFile(randomBytes(2 << 20)),
        });
        const fetched = () => count(f, 'GET /osp/v1/blobs');
        // It comes with the same news as the form that needs the film.
        f.server.describe({ media_network: 'wifi' });
        f.server.addForm('form-1', { attachments: [film()] });
        forgetLog(f.server);
        await f.do(() => f.engine.sendNow());
        expect(fetched()).toBe(0);
        f.server.describe();
        await f.do(() => f.engine.sendNow());
        expect(fetched()).toBeGreaterThan(1);

        f.server.addForm('form-1', { attachments: [film()] });
        forgetLog(f.server);
        f.between(
            at('GET', '/blobs/', (next) => async (...args) => {
                await f.vault.setWifiOnly(true);
                return next(...args);
            }),
        );
        await f.do(() => f.engine.sendNow());
        expect(fetched()).toBe(1);
    }, 20_000);

    it('does not wait out the failures of one network on another', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { id, instance } = await f.record();
        f.direct();
        // Something on the way lets the checks through and breaks everything else.
        f.between(at('POST', '/packages', () => async () => answer(502)));
        await f.reopen({ unlock: false });
        await f.world.pass(100 * minute);
        expect(f.state.nextTry - f.world.now).toBeGreaterThan(20 * minute);
        f.direct();
        // As long as the new network does not work either, nothing is tried.
        f.between(at('GET', '/hello', () => noNetwork));
        forgetLog(f.server);
        f.world.networkChanged();
        await f.world.pass(minute);
        expect([f.state.connection, count(f, 'POST')]).toEqual(['offline', 0]);
        expect(progress(f, id)?.nextAt).toBeGreaterThan(f.world.now);
        f.direct();
        f.world.networkChanged();
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
    }, 20_000);

    it('goes on waiting on the same network while the server is in trouble', async () => {
        const f = await Field.ready();
        await f.record();
        f.between(at('POST', '/packages', () => async () => answer(502)));
        await f.record();
        await f.world.pass(60 * minute);
        forgetLog(f.server);
        const { nextTry } = f.state;
        await f.world.pass(nextTry - f.world.now - minute);
        expect(f.state.connection).toBe('fair');
        expect(count(f, 'POST')).toBe(0);
    });

    it('checks the network once more that came in the middle of a check', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        f.world.networkChanged({ offline: true });
        const { instance } = await f.record();
        await f.world.pass(minute);
        f.direct();
        let checks = 0;
        f.between(
            at('GET', '/hello', (next) => (...args) => {
                if (++checks === 2) f.world.networkChanged();
                return next(...args);
            }),
        );
        f.world.networkChanged();
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
    });

    it('works while the store is locked, also after a restart', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { instance } = await f.record({ files: { 'photo.jpg': photo } });
        await f.reopen({ unlock: false });
        expect(f.state).toMatchObject({ locked: true, unsent: 1 });
        // On mobile data too, because the administrator has nothing against it.
        f.world.networkChanged({ offline: false, metered: true });
        f.direct();
        await f.world.pass(10 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state).toMatchObject({ locked: true, unsent: 0 });
        await f.do(() => f.vault.unlock(goodPin));
        expect(await f.states()).toEqual(['sent']);
    });

    it('is done by one tab, and seen in all', async () => {
        const f = await Field.ready();
        const second = f.world.tab();
        const device = f.open(second);
        await second.do(() => device.start());
        const other = await second.do(() => device.engine(f.person));
        const { instance } = await f.record({ files: { 'photo.jpg': photo } });
        expect(other.state.unsent).toBe(1);
        await f.world.pass(minute);
        expect(f.server.stored).toEqual([instance]);
        expect([f.state.unsent, other.state.unsent]).toEqual([0, 0]);
        // The tab that did the work goes; the other one takes over.
        f.tab.kill();
        await second.do(() => other.vault.unlock(goodPin));
        const id = await second.do(async () => {
            const id = await other.vault.records.create({
                form: 'form-1',
                version: 'form-1-v1',
                instance: 'uuid:2',
                xml: '<a/>',
                title: '',
            });
            await other.finalise(id);
            return id;
        });
        await f.world.pass(minute);
        expect(f.server.records.has('uuid:2')).toBe(true);
        expect(other.state.progress.has(id)).toBe(false);
    });
});

describe('keeping and checking in', () => {
    it('deletes the copy of a sent record when its time has come, with or without a connection', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', { settings: { auto_send: true, keep_sent_days: 2, allow_edit_sent: false } });
        });
        await f.record({ files: { 'photo.jpg': photo } });
        await f.sync();
        f.world.network = noNetwork;
        f.world.now += 47 * 60 * minute;
        await f.reopen({ unlock: true });
        expect(await f.states()).toEqual(['sent']);
        f.world.now += 2 * 60 * minute;
        await f.reopen({ unlock: true });
        await f.world.pass(1000);
        expect(await f.states()).toEqual([]);
        const files = await f.do(() => f.vault.db.read(['chunks'], (tx) => tx.objectStore('chunks').count()));
        expect(files).toBe(1); // the form's own file
    });

    it('deletes it as soon as it is sent when the form says so', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', { settings: { auto_send: true, keep_sent_days: 0, allow_edit_sent: false } });
        });
        const { instance } = await f.record({ files: { 'photo.jpg': photo } });
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect(await f.states()).toEqual([]);
        expect(f.state).toMatchObject({ unsent: 0, error: null });
    });

    it('deletes by hand only copies that the server has and nobody needs here', async () => {
        const f = await Field.ready();
        const [sent, asked, lost] = [
            await f.record({ files: { 'photo.jpg': photo } }),
            await f.record(),
            await f.record(),
        ];
        await f.sync();
        f.server.review(asked.instance, 'has_issues', { may_edit: true });
        f.server.records.delete(lost.instance);
        f.server.delete('submission', f.server.itemOf(lost.instance));
        await f.sync();
        f.world.network = noNetwork;
        const [waiting, draft] = [await f.record(), await f.draft({ files: { 'photo.jpg': photo } })];
        const list = () => f.do(() => f.vault.records.list('draft', 'final', 'sent'));
        const ids = async () => (await list()).map((r) => r.id).sort();
        const all = await ids();
        expect(all).toHaveLength(5);
        expect((await list()).filter((r) => r.mayForget).map((r) => r.id)).toEqual([sent.id]);

        // While a form is open, a record of it may be about to be corrected.
        const letGo = await f.do(() => f.vault.library.hold('form-1-v1'));
        await expect(f.do(() => f.vault.records.forget(all))).rejects.toMatchObject({
            code: 'copies_in_use',
        });
        expect(await ids()).toEqual(all);
        letGo();
        await f.do(() => f.vault.records.forget(all));
        expect(await ids()).toEqual([asked.id, lost.id, waiting.id, draft.id].sort());
        expect(await f.do(() => f.vault.files.list(sent.id))).toEqual([]);
        expect(f.server.records.has(sent.instance)).toBe(true);
        f.direct();
        await f.sync();
        expect(f.server.records.has(waiting.instance)).toBe(true);
    });

    it('deletes a record by hand with its corrections, and only once they are sent', async () => {
        const f = await Field.ready();
        const may = async () =>
            (await f.do(() => f.vault.records.list('final', 'sent'))).map((r) => r.mayForget);
        const remove = (id: string) => f.do(() => f.vault.records.forget([id]));
        const [first, other] = [await f.record({ files: { 'a.jpg': photo } }), await f.record()];
        await f.sync();
        expect(await may()).toEqual([true, true]);
        f.world.network = noNetwork;
        const second = await f.draft({ corrects: first.id });
        const states = async () => (await f.states()).toSorted();
        // If she gives the correction up, she goes on with the copy from before.
        expect((await may()).filter(Boolean)).toHaveLength(1);
        await remove(first.id);
        expect(await states()).toEqual(['draft', 'sent', 'sent']);
        await f.do(() => f.engine.finalise(second.id));
        await remove(first.id);
        expect(await states()).toEqual(['sent', 'sent', 'waiting']);
        f.direct();
        await f.sync();
        // The office wants the newer one corrected: then the older one stays with it.
        f.server.review(second.instance, 'has_issues', { may_edit: true });
        await f.sync();
        await remove(first.id);
        expect(await states()).toEqual(['sent', 'sent', 'sent']);
        f.server.review(second.instance, 'approved');
        await f.sync();
        expect(await may()).toEqual([true, true, true]);
        await remove(second.id);
        expect((await f.do(() => f.vault.records.list('sent'))).map((r) => r.id)).toEqual([other.id]);
        expect(await f.do(() => f.vault.files.list(first.id))).toEqual([]);
    });

    it('deletes copies also when nothing else can be stored', async () => {
        const f = await Field.ready();
        const { id } = await f.record({ files: { 'photo.jpg': photo } });
        await f.sync();
        f.tab.full = (store) => store === 'past';
        await f.do(() => f.vault.records.forget([id]));
        expect(await f.states()).toEqual([]);
    });

    it('tells the administrators what is still unsent', async () => {
        const f = await Field.ready();
        await f.draft();
        f.server.reject = () => 'too_large';
        await f.record();
        const made = f.world.now;
        await f.sync();
        const [device] = f.server.devices.values();
        expect(device?.checkins.at(-1)).toMatchObject({
            app: '0.1.0',
            unsent: 1,
            drafts: 1,
            oldest_unsent: made,
            commands: [],
        });
    });

    it('says when the clock is wrong or the device was away for too long', async () => {
        const f = await Field.ready();
        expect(f.state).toMatchObject({ clockSkewMs: null, offlineTooLong: false });
        f.server.ahead = 3 * day;
        await f.sync();
        await f.sync();
        expect(f.state.clockSkewMs).toBe(-3 * day);
    });

    it('opens the store after too long without news only once there are some again', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.describe({ max_offline_days: 3 });
        });
        f.world.network = noNetwork;
        const { instance } = await f.record();
        f.world.now += 3 * day - minute;
        await f.reopen({ unlock: true });
        f.world.now += 2 * minute;
        await f.reopen({ unlock: false });
        await f.world.pass(1000);
        expect(f.state.offlineTooLong).toBe(true);
        for (let i = 0; i < 12; i++) {
            // Not a try of the PIN: nobody has looked at it.
            await expect(f.do(() => f.vault.unlock(goodPin))).rejects.toMatchObject({
                code: 'offline_too_long',
            });
        }
        // Records go although the server does not tell anything.
        f.direct();
        f.between(at('GET', '/pull', () => async () => answer(500)));
        await f.sync();
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state.offlineTooLong).toBe(true);
        f.direct();
        await f.sync();
        expect(f.state).toMatchObject({ offlineTooLong: false, locked: true, error: null });
        await f.do(() => f.vault.unlock(goodPin));
        expect(await f.states()).toEqual(['sent']);
    });
});

describe('a finished record whose sealed bytes cannot be read any more', () => {
    /** Takes away a piece of one part of a package, as bad storage does. */
    const damage = (f: Field, record: string, part: number) =>
        f.do(() =>
            f.vault.db.write(['outbox', 'sealed'], async (tx) => {
                const [p] = await tx.objectStore('outbox').index('record').getAll(record);
                await tx.objectStore('sealed').delete([p?.bytes ?? '', part, 0]);
            }),
        );

    it.each([
        ['answers', 0],
        ['photo', 1],
    ])('does not hold up the others, and is made again from the %s here', async (_what, part) => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const files = { 'a.jpg': 'photo' };
        const broken = await f.record({ files });
        const others = [await f.record({ files }), await f.record()];
        await damage(f, broken.id, part);
        f.direct();
        await f.sync();
        expect([...f.server.records.keys()].sort()).toEqual(others.map((r) => r.instance).sort());
        expect(f.state).toMatchObject({ unsent: 1, attention: 1, error: 'damaged' });
        const { summary } = await f.do(() => f.vault.records.open(broken.id));
        expect(summary).toMatchObject({ state: 'attention', reason: 'damaged' });

        await f.do(() => f.engine.retry(broken.id));
        await f.sync();
        expect(f.server.records.get(broken.instance)?.files[0]?.bytes.toString()).toBe('photo');
        expect(f.state).toMatchObject({ unsent: 0, attention: 0, error: null });
    });

    it('is kept also where nobody can make it again, and the office hears that it is unsent', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const broken = await f.record();
        const other = await f.record({ files: { 'a.jpg': 'photo' } });
        await damage(f, broken.id, 0);
        f.direct();
        f.server.fail = () => 'busy';
        f.server.order('c-1', { type: 'wipe', records: 'send' });
        await f.sync();
        f.server.fail = () => undefined;
        await f.sync();
        await f.sync();
        expect([...f.server.records.keys()]).toEqual([other.instance]);
        expect(f.state).toMatchObject({ locked: true, unsent: 1, attention: 1 });
        const [device] = f.server.devices.values();
        expect(device?.checkins.at(-1)).toMatchObject({ unsent: 1 });
    });

    it('is tried again by itself while the storage may only be out of reach', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { instance } = await f.record();
        f.direct();
        const { getAll } = IDBObjectStore.prototype;
        let faults = Number.POSITIVE_INFINITY;
        const read = vi.spyOn(IDBObjectStore.prototype, 'getAll').mockImplementation(function (
            this: IDBObjectStore,
            ...args
        ) {
            if (this.name === 'sealed' && faults-- > 0) throw new DOMException('', 'UnknownError');
            return getAll.apply(this, args);
        });
        try {
            await f.sync();
            expect(f.state).toMatchObject({ unsent: 1, attention: 0, error: 'storage_unavailable' });
            await f.world.pass(20 * minute);
            expect(f.state).toMatchObject({ unsent: 1, attention: 1 });
            // The person presses "Send now" once more, and this time the first try alone goes wrong.
            faults = 1;
            await f.sync();
            await f.world.pass(20 * minute);
        } finally {
            read.mockRestore();
        }
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state).toMatchObject({ unsent: 0, attention: 0, error: null });
    });
});

it('finishes and sends records while another one on the device is damaged', async () => {
    const f = await Field.ready();
    const [draft, first] = [await f.draft(), await f.record()];
    await f.sync();
    await f.do(() =>
        f.vault.db.write(['records'], async (tx) => {
            for (const id of [draft.id, first.id]) {
                const row = await tx.objectStore('records').get(id);
                if (row) await tx.objectStore('records').put({ ...row, box: row.box.slice(1) });
            }
        }),
    );
    const next = await f.record({ files: { 'a.jpg': 'photo' } });
    await f.sync();
    expect(f.server.records.has(next.instance)).toBe(true);
    expect(f.state).toMatchObject({ unsent: 0, drafts: 1, error: null });
});

it('sends the others also when a record has come without an ID', async () => {
    const f = await Field.ready();
    f.server.reject = (m) => (m.instance ? undefined : 'bad_manifest');
    f.world.network = noNetwork;
    await f.do(async () => {
        const about = { form: 'form-1', version: 'form-1-v1', instance: '', xml: '<data/>', title: '' };
        await f.engine.finalise(await f.vault.records.create(about));
    });
    const { instance } = await f.record();
    f.direct();
    await f.sync();
    expect(f.server.records.has(instance)).toBe(true);
});
