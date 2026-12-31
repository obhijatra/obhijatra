// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What a server may change after a device has joined it: its signing key, its address, its rules, and
// who can open the records of a form. And what somebody else may not.
import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { describe, expect, it } from 'vitest';
import type { Sealing } from '@/device';
import { readPolicy } from '@/device/sync/messages';
import { Field, noNetwork } from './field';
import { TestKey, sha256 } from './server';

const minute = 60_000;

const newHolder = async () => {
    const identity = await generateHybridIdentity();
    return { identity, recipient: await identityToRecipient(identity) };
};

const personRow = (f: Field) => f.do(() => f.vault.personRow());
const trusted = async (f: Field) => (await personRow(f)).siteKeys.map((k) => k.kid);

describe('the description of the server', () => {
    it('is ignored unless a trusted key signed it for this server', async () => {
        const f = await Field.ready();
        const before = await personRow(f);
        const thief = TestKey.make();
        const describeSite = (descriptor: string) =>
            f.server.put('site', f.server.id, { name: 'X', languages: ['en'], policy: {}, descriptor });
        const { key, url } = f.server;
        const lies = [
            // Another key, with its own name on it or on the old one.
            thief.sign('site', {
                v: 1,
                id: f.server.id,
                name: 'X',
                url,
                jwk: thief.jwk,
                seal: [],
                iat: 9e12,
            }),
            thief.sign('site', { v: 1, id: f.server.id, name: 'X', url, jwk: key.jwk, seal: [], iat: 9e12 }),
            // The right key, but another server, a key it does not sign with, or an old description.
            f.server.descriptor({ id: 'another', url: 'https://thief.example.org' }),
            f.server.descriptor({ jwk: thief.jwk, url: 'https://thief.example.org' }),
            f.server.descriptor({ iat: 1, url: 'https://thief.example.org' }),
            key.sign('page', { v: 1, id: f.server.id, url: 'https://thief.example.org', jwk: key.jwk }),
            'nonsense',
        ];
        for (const lie of lies) {
            describeSite(lie);
            await f.sync();
            expect(f.state.error).toBe(null);
            const { siteKeys, seal, siteIat } = await personRow(f);
            expect([siteKeys, seal, siteIat]).toEqual([before.siteKeys, before.seal, before.siteIat]);
            expect(f.state.movedTo).toBe('');
        }
    });

    it('can change the key: both are believed until the new one has signed a page', async () => {
        const f = await Field.ready();
        const old = f.server.key;
        const next = TestKey.make();
        f.server.nextKey = next;
        f.server.describe();
        await f.sync();
        expect(await trusted(f)).toEqual([old.kid, next.kid]);
        // Still the old one, for as long as the administrator wants.
        await f.record();
        await f.sync();
        expect([await f.states(), await trusted(f)]).toEqual([['sent'], [old.kid, next.kid]]);

        f.server.key = next;
        f.server.nextKey = undefined;
        await f.record();
        await f.sync();
        expect(await f.states()).toEqual(['sent', 'sent']);
        expect(await trusted(f)).toEqual([next.kid]);

        // Whoever finds the old key later can do nothing with it.
        f.server.key = old;
        await f.sync();
        expect(f.state.error).toBe('bad_page');
        await f.record();
        await f.sync();
        expect(f.state.unsent).toBe(1);
        f.server.key = next;
        await f.sync();
        expect(f.state).toMatchObject({ unsent: 0, error: null });
    });

    it('can call off a change of the key', async () => {
        const f = await Field.ready();
        const next = TestKey.make();
        f.server.nextKey = next;
        f.server.describe();
        await f.sync();
        expect((await trusted(f)).length).toBe(2);
        f.server.nextKey = undefined;
        await f.world.pass(minute);
        f.server.describe();
        await f.sync();
        expect(await trusted(f)).toEqual([f.server.key.kid]);
        f.server.key = next;
        await f.sync();
        expect(f.state.error).toBe('bad_page');
    });

    it('can be a page of the new key that the device missed the announcement of', async () => {
        const f = await Field.ready();
        f.server.key = TestKey.make();
        f.server.describe();
        await f.sync();
        // The device cannot tell this from a thief. Its records are safe, and it says what is wrong.
        expect(f.state.error).toBe('bad_page');
        await f.record();
        await f.sync();
        expect(await f.states()).toEqual(['waiting']);
    });

    it('names keys to seal records to, and every one of them can open what is finished then', async () => {
        const f = await Field.ready();
        const [second, third] = [await newHolder(), await newHolder()];
        const readable = async (...holders: { identity: string }[]) => {
            await f.record();
            await f.sync();
            const id = [...f.server.packages.keys()].at(-1) as string;
            const tries = holders.map((h) => f.server.openFor(id, h.identity));
            return (await Promise.allSettled(tries)).map((t) => t.status === 'fulfilled');
        };
        const all = [f.server, second, third];
        expect(await readable(...all)).toEqual([true, false, false]);

        // While it changes its key it names the old and the new one. No form has to say anything.
        f.server.seal = [f.server.recipient, second.recipient];
        await f.world.pass(minute);
        f.server.describe();
        await f.sync();
        expect(await readable(...all)).toEqual([true, true, false]);
        // An older description takes nothing back, and one with a key of another kind counts for nothing.
        for (const more of [
            { iat: 1, seal: [third.recipient] },
            { seal: [third.recipient, 'age1classic'] },
            { seal: [] },
        ]) {
            const descriptor = f.server.descriptor(more);
            f.server.put('site', f.server.id, { name: 'X', languages: ['en'], policy: {}, descriptor });
            await f.sync();
            expect(await readable(...all)).toEqual([true, true, false]);
        }
        // Whatever a form that is not end-to-end encrypted says about keys is passed over.
        f.server.addForm('form-1', { encryption: { mode: 'sealed', recipients: [third.recipient] } });
        await f.sync();
        expect(f.state.keysChanged).toEqual([]);
        expect(await readable(...all)).toEqual([true, true, false]);
    });

    it('is recognised by any key that the device trusts, while the server changes its key', async () => {
        const f = await Field.ready();
        const old = f.server.key;
        f.server.nextKey = TestKey.make();
        f.server.describe();
        await f.sync();
        // New codes use the new key already; this device still gets pages signed by the old one.
        [f.server.key, f.server.nextKey] = [f.server.nextKey, old];
        expect(
            (await (await f.world.network(f.tab, `${f.server.url}/osp/v1/hello`, {})).json()).fingerprints,
        ).toEqual([f.server.key.kid, old.kid]);
        await f.record();
        await f.sync();
        expect(f.state).toMatchObject({ connection: 'fair', unsent: 0, error: null });

        // Another server with the same ID is not the same server.
        f.server.key = TestKey.make();
        f.server.nextKey = undefined;
        await f.record();
        await f.world.pass(10 * minute);
        expect(f.state).toMatchObject({ connection: 'offline', unsent: 1 });
    });

    it('may name a new address: the app says so and goes on where it is', async () => {
        const f = await Field.ready();
        const moveTo = async (url: string | undefined) => {
            await f.world.pass(minute);
            const descriptor = f.server.descriptor({ url });
            f.server.put('site', f.server.id, { name: 'X', languages: ['en'], policy: {}, descriptor });
            await f.sync();
            await f.record();
            await f.sync();
            expect(f.state).toMatchObject({ unsent: 0, error: null });
            return f.state.movedTo;
        };
        expect(await moveTo(undefined)).toBe('');
        expect(await moveTo('http://plain.example.org')).toBe('');
        expect(await moveTo('https://new.example.org')).toBe('https://new.example.org');
        await f.reopen({ unlock: false });
        expect(f.state.movedTo).toBe('https://new.example.org');
        await f.reopen({ unlock: true });
        expect(await moveTo(f.server.url)).toBe('');
    });

    it('may name another address from the beginning, or none at all', async () => {
        const f = await Field.empty();
        f.server.addForm('form-1');
        f.server.announces = false;
        await f.join();
        expect(f.state.movedTo).toBe('');
        const g = await Field.empty();
        const known = g.server.descriptor.bind(g.server);
        // The administrator joined people by the address inside the office.
        g.server.descriptor = (more = {}) => known({ url: 'https://outside.example.org', ...more });
        await g.join();
        expect(g.state).toMatchObject({ movedTo: '', error: null });
        g.server.descriptor = known;
    });
});

describe('the rules of the server', () => {
    it('set no limit where a number is missing or 0, except for the PIN, the lock and large files', async () => {
        const none = {
            pin_min: 6,
            lock_after_s: 900,
            max_offline_days: 0,
            media_network: 'any',
            max_file_bytes: 499 * 1024 * 1024,
            min_app: '',
        };
        const zero = { pin_min: 0, lock_after_s: 0, max_offline_days: 0, max_file_bytes: 0, min_app: '' };
        for (const policy of [undefined, 'nonsense', {}, zero, { pin_min: -1, max_offline_days: '30' }]) {
            expect(readPolicy(policy)).toEqual(none);
        }
        expect(readPolicy({ pin_min: 8, max_offline_days: 400, media_network: 'wifi' })).toEqual({
            ...none,
            pin_min: 8,
            max_offline_days: 400,
            media_network: 'wifi',
        });
        // Values that would lock people out or lose their files.
        expect(readPolicy({ pin_min: 1, lock_after_s: 1, max_file_bytes: 2 ** 40 })).toEqual({
            ...none,
            pin_min: 4,
            lock_after_s: 30,
        });

        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.describe({ max_offline_days: 0, min_app: '' });
        });
        f.world.network = noNetwork;
        f.world.now += 1000 * 24 * 60 * minute;
        await f.reopen({ unlock: true });
        expect(f.state).toMatchObject({ offlineTooLong: false, updateNeeded: false });
        await f.record();
    });

    it('limit the size of a file', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.describe({ max_file_bytes: 1000 });
        });
        const { id } = await f.draft({ files: { 'a.jpg': 'x'.repeat(1000) } });
        const add = f.do(() => f.vault.files.add(id, 'b.jpg', 'image/jpeg', new Blob(['x'.repeat(1001)])));
        await expect(add).rejects.toMatchObject({ code: 'file_too_large' });
    });

    it('may ask for a newer app: no new records then, but what was begun is finished and sent', async () => {
        const f = await Field.ready();
        const { id } = await f.draft();
        expect(f.state.updateNeeded).toBe(false);
        f.server.describe({ min_app: '0.2.0' });
        await f.sync();
        expect(f.state.updateNeeded).toBe(true);
        await expect(f.draft()).rejects.toMatchObject({ code: 'update_needed' });
        await f.do(() => f.engine.finalise(id));
        await f.draft({ corrects: id });
        await f.sync();
        expect(f.server.records.size).toBe(1);
        f.server.describe({ min_app: '0.1.0' });
        await f.sync();
        expect(f.state.updateNeeded).toBe(false);
        await f.draft();
    });
});

describe('who can open the records of a form', () => {
    /** A server with one form that only this holder can read, whose key the person has accepted. */
    async function ready() {
        const [ana, thief] = [await newHolder(), await newHolder()];
        const f = await Field.ready((s) =>
            s.addForm('form-1', { encryption: { mode: 'e2ee', recipients: [ana.recipient] } }),
        );
        await f.accept();
        const name = async (mode: string, ...recipients: string[]) => {
            f.server.addForm('form-1', { encryption: { mode, recipients } });
            await f.sync();
        };
        const form = async (id = 'form-1') => (await f.do(() => f.vault.library.form(id)))!;
        /** Sends a record and tries to read it as each of them. */
        const readable = async (id = 'form-1') => {
            await f.record({ form: id });
            await f.sync();
            const sent = [...f.server.packages.keys()].at(-1) as string;
            const can = (identity: string) =>
                f.server.openFor(sent, identity).then(
                    () => true,
                    () => false,
                );
            return {
                ana: await can(ana.identity),
                thief: await can(thief.identity),
                server: await can(f.server.identity),
            };
        };
        return { f, ana, thief, name, form, readable };
    }

    const onlyAna = { ana: true, thief: false, server: false };

    it('is asked before the first record, with the fingerprints that the key holder sees', async () => {
        const ana = await newHolder();
        const f = await Field.ready((s) =>
            s.addForm('form-1', { encryption: { mode: 'e2ee', recipients: [ana.recipient] } }),
        );
        const form = (await f.do(() => f.vault.library.form('form-1')))!;
        const sum = Buffer.from(sha256(ana.recipient), 'hex');
        const bits = [...sum].map((b) => b.toString(2).padStart(8, '0')).join('');
        const letters = Array.from({ length: 20 }, (_, i) =>
            'abcdefghijklmnopqrstuvwxyz234567'.charAt(Number.parseInt(bits.slice(5 * i, 5 * i + 5), 2)),
        ).join('');
        const shown = letters.replace(/(.{4})(?!$)/g, '$1 ');
        expect(shown).toMatch(/^([a-z2-7]{4} ){4}[a-z2-7]{4}$/);
        expect(form).toMatchObject({
            sealing: { mode: 'e2ee', keys: [shown] },
            sealingQuestion: 'first',
            sealingChange: { mode: 'e2ee', keys: [shown] },
        });
        // This is nothing new, so nobody is disturbed before they open the form.
        expect(f.state.keysChanged).toEqual([]);
        await expect(f.draft()).rejects.toMatchObject({ code: 'keys_not_accepted' });
        await f.accept();
        expect(await f.do(() => f.vault.library.form('form-1'))).toMatchObject({
            sealing: { mode: 'e2ee', keys: [shown] },
            sealingQuestion: '',
            sealingChange: null,
        });
        await f.record();
        await f.sync();
        expect(await f.states()).toEqual(['sent']);
    });

    it('is asked before a draft is finished, if the form was not end-to-end encrypted before', async () => {
        const f = await Field.ready();
        const { id } = await f.draft();
        const ana = await newHolder();
        f.server.addForm('form-1', { encryption: { mode: 'e2ee', recipients: [ana.recipient] } });
        await f.sync();
        await expect(f.do(() => f.engine.finalise(id))).rejects.toMatchObject({ code: 'keys_not_accepted' });
        expect(await f.states()).toEqual(['draft']);
        await f.accept();
        await f.do(() => f.engine.finalise(id));
        await f.sync();
        expect(await f.states()).toEqual(['sent']);
        const sent = [...f.server.packages.keys()][0] as string;
        expect((await f.server.openFor(sent, ana.identity)).xml).toContain('Rahima');
    });

    it('stays as it was when an end-to-end form names another key, until the person says yes', async () => {
        const { f, ana, thief, name, form, readable } = await ready();
        expect(await readable()).toEqual(onlyAna);
        expect((await form()).sealing).toMatchObject({ mode: 'e2ee' });
        expect(f.state.keysChanged).toEqual([]);

        await name('e2ee', ana.recipient, thief.recipient);
        expect(f.state.keysChanged).toEqual(['form-1']);
        const { sealing, sealingChange, sealingQuestion } = await form();
        expect(sealingChange).toEqual({ mode: 'e2ee', keys: [sealing.keys[0], expect.any(String)] });
        expect(sealingQuestion).toBe('keys');
        // Work goes on meanwhile, sealed to those who were known, also in another tab or after a restart.
        expect(await readable()).toEqual(onlyAna);
        await f.reopen({ unlock: true });
        expect(await readable()).toEqual(onlyAna);
        expect(f.state.keysChanged).toEqual(['form-1']);

        await f.accept();
        expect(f.state.keysChanged).toEqual([]);
        expect(await form()).toMatchObject({ sealing: sealingChange, sealingChange: null });
        expect(await readable()).toEqual({ ana: true, thief: true, server: false });
    });

    it('stays as it was when the key is replaced by another', async () => {
        const { f, thief, name, form, readable } = await ready();
        await name('e2ee', thief.recipient);
        expect((await form()).sealingQuestion).toBe('keys');
        expect(await readable()).toEqual(onlyAna);
        await f.accept();
        expect(await readable()).toEqual({ ana: false, thief: true, server: false });
    });

    it('is asked about when the server wants to read the records itself', async () => {
        const { f, name, form, readable } = await ready();
        await name('sealed', f.server.recipient);
        expect(await form()).toMatchObject({
            sealing: { mode: 'e2ee' },
            sealingQuestion: 'opened',
            sealingChange: { mode: 'sealed', keys: [] },
        });
        expect(f.state.keysChanged).toEqual(['form-1']);
        expect(await readable()).toEqual(onlyAna);
        await f.accept();
        expect(await readable()).toEqual({ ana: false, thief: false, server: true });
    });

    it('is not agreed to for keys that the person has not seen', async () => {
        const { f, ana, thief, name, form, readable } = await ready();
        const other = await newHolder();
        await name('e2ee', ana.recipient, other.recipient);
        const shown = (await form()).sealingChange as Sealing;
        await name('e2ee', ana.recipient, thief.recipient);
        await expect(f.do(() => f.vault.library.acceptSealing('form-1', shown))).rejects.toMatchObject({
            code: 'not_compared',
        });
        expect(await readable()).toEqual(onlyAna);
        // The change is taken back, and with it the question.
        await name('e2ee', ana.recipient);
        expect(f.state.keysChanged).toEqual([]);
        expect(await form()).toMatchObject({ sealingQuestion: '', sealingChange: null });
    });

    it('needs no question when somebody can no longer read, but one when they come back', async () => {
        const { f, ana, thief, name, form, readable } = await ready();
        await name('e2ee', ana.recipient, thief.recipient);
        await f.accept();
        await name('e2ee', ana.recipient);
        expect(f.state.keysChanged).toEqual([]);
        expect(await readable()).toEqual(onlyAna);
        await name('e2ee', ana.recipient, thief.recipient);
        expect((await form()).sealingQuestion).toBe('keys');
        expect(await readable()).toEqual(onlyAna);
    });

    it('stays with those who were accepted when the server names nobody', async () => {
        const { f, ana, name, form, readable } = await ready();
        for (const mode of ['e2ee', 'a later way']) {
            await name(mode);
            expect(await form()).toMatchObject({ sealing: { mode: 'e2ee' }, sealingChange: null });
            expect((await form()).sealingQuestion).toBe(mode === 'e2ee' ? 'none_left' : '');
            expect(await readable()).toEqual(onlyAna);
        }
        await name('e2ee', ana.recipient);
        expect((await form()).sealingQuestion).toBe('');
        expect(f.state.keysChanged).toEqual([]);
    });

    it('is remembered when the form is deleted, comes back under another ID, or the store is gone', async () => {
        const { f, ana, thief, form, readable } = await ready();
        const { id } = await f.draft();
        f.server.delete('form', 'form-1');
        await f.sync();
        // A draft is finished with the keys that were accepted …
        await f.do(() => f.engine.finalise(id));
        await f.sync();
        const sent = [...f.server.packages.keys()].at(-1) as string;
        await expect(f.server.openFor(sent, ana.identity)).resolves.toBeDefined();
        // … and a form of the same name does not begin afresh, whoever sends it.
        f.server.addForm('form-9', { encryption: { mode: 'sealed' } });
        f.server.startAgain();
        await f.sync();
        expect((await form('form-9')).sealingQuestion).toBe('opened');
        expect(await readable('form-9')).toEqual(onlyAna);
        f.server.addForm('form-9', { encryption: { mode: 'e2ee', recipients: [ana.recipient] } });
        await f.sync();
        expect((await form('form-9')).sealingQuestion).toBe('');
        // In another project it is another form.
        f.server.addForm('form-3', { project: 'project-2', encryption: { mode: 'sealed' } });
        await f.sync();
        expect((await form('form-3')).sealingQuestion).toBe('');

        // The PIN is lost, and the same person joins again.
        const [device] = [...f.server.devices.values()];
        await f.join(device?.account);
        f.server.addForm('form-9', { encryption: { mode: 'e2ee', recipients: [ana.recipient] } });
        await f.sync();
        expect((await form('form-9')).sealingQuestion).toBe('');
        f.server.addForm('form-9', { encryption: { mode: 'e2ee', recipients: [thief.recipient] } });
        await f.sync();
        expect(await readable('form-9')).toEqual(onlyAna);
        // Another person on this device is asked for themselves.
        await f.join();
        expect((await form('form-9')).sealingQuestion).toBe('first');
    });
});
