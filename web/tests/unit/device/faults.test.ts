// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Weeks of bad luck: requests, answers and tabs are lost at random, disks fill up, servers restart.
// Whatever happens, a record that was finished arrives exactly once and is never lost.
//
//     FAULT_SEED=17 npx vitest run tests/unit/device/faults.test.ts     one story again
//     FAULT_RUNS=500 npx vitest run tests/unit/device/faults.test.ts    many stories
import { randomBytes } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { isCode } from '@/device';
import { Field, type Net, answer } from './field';
import { sha256 } from './server';
import { goodPin } from './shared/place';

const minute = 60_000;

/** The same numbers for the same seed. */
function numbers(seed: number) {
    let a = seed * 0x9e3779b1;
    const next = () => {
        a = (a + 0x6d2b79f5) | 0;
        let t = Math.imul(a ^ (a >>> 15), 1 | a);
        t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
        return ((t ^ (t >>> 14)) >>> 0) / 4_294_967_296;
    };
    return {
        chance: (p: number) => next() < p,
        upTo: (n: number) => Math.floor(next() * n),
        pick: <T>(from: T[]) => from[Math.floor(next() * from.length)] as T,
    };
}

interface Expected {
    id: string;
    instance: string;
    xml: string;
    files: Record<string, string>;
    /** finalise() has said that the record is safe. */
    promised: boolean;
}

class Story {
    private readonly r: ReturnType<typeof numbers>;
    private readonly records: Expected[] = [];
    private readonly late: (() => Promise<unknown>)[] = [];
    /** Switches all bad luck off. */
    private calm = false;
    private readonly drafts = new Map<string, string>();

    private constructor(
        private readonly f: Field,
        seed: number,
    ) {
        this.r = numbers(seed);
        f.between((next) => this.unreliable(next));
        this.jinx();
    }

    static async play(seed: number): Promise<{ sent: number; requests: number }> {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.addForm(
                'form-2',
                { settings: { auto_send: false, keep_sent_days: 30, allow_edit_sent: true } },
                'two',
            );
        });
        const story = new Story(f, seed);
        for (let i = 0; i < 30; i++) {
            await story.event();
            await story.check();
        }
        await story.end();
        return { sent: f.server.stored.length, requests: f.server.log.length };
    }

    /** Gives the tab a small chance to end, or to find the disk full, at every step. */
    private jinx(): void {
        const { tab } = this.f;
        tab.killer = () => !this.calm && this.r.chance(0.003);
        tab.full = () => !this.calm && this.r.chance(0.01);
        tab.randomValue = this.r.upTo(100) / 100;
    }

    private unreliable(next: Net): Net {
        const { r, f } = this;
        return async (tab, url, init) => {
            if (this.calm || r.chance(0.6)) return next(tab, url, init);
            const lost = () => new TypeError('connection reset');
            switch (r.upTo(11)) {
                case 0:
                    throw lost();
                case 1: // The answer is lost after the server has done its work.
                    await next(tab, url, init);
                    throw lost();
                case 2: {
                    // The network repeats the request.
                    const reply = await next(tab, url, init);
                    await next(tab, url, init);
                    return reply;
                }
                case 3: // The request arrives long after the device has given up.
                    this.late.push(() => next(tab, url, { ...init, signal: null }));
                    if (r.chance(0.5)) throw lost();
                    return f.world.silence(init);
                case 4:
                    return answer(500);
                case 5:
                    return answer(503, {}, { 'Retry-After': String(r.upTo(600)) });
                case 6:
                    return answer(429, {}, { 'Retry-After': '5' });
                case 7:
                    return answer(200, '<html>Please sign in</html>');
                case 8:
                    f.server.forgetNonces();
                    return next(tab, url, init);
                case 9: {
                    // The answer breaks off, or stops for ever, in the middle.
                    const reply = await next(tab, url, init);
                    const whole = new Uint8Array(await reply.arrayBuffer());
                    const stalls = r.chance(0.5);
                    const body = new ReadableStream({
                        start: (c) => c.enqueue(whole.subarray(0, Math.floor(whole.length / 2))),
                        pull: (c) => (stalls ? new Promise(() => {}) : c.error(lost())),
                    });
                    return new Response(body, { status: reply.status, headers: reply.headers });
                }
                default:
                    f.server.forgetPieces();
                    return next(tab, url, init);
            }
        };
    }

    private async event(): Promise<void> {
        const { r, f } = this;
        if (f.tab.dead) return this.reopen();
        switch (r.upTo(12)) {
            case 0:
            case 1:
            case 2:
            case 3:
                return this.record();
            case 4:
                return this.draft();
            case 5:
                return f.world.pass(r.upTo(60) * 1000);
            case 6:
                return f.world.pass(r.upTo(15) * minute);
            case 7:
                return void (await f.world.attempt(f.tab, () => f.engine.sendNow()));
            case 8:
                f.tab.kill();
                return this.reopen();
            case 9:
                if (f.vault.unlocked) await f.world.attempt(f.tab, () => f.vault.lock());
                return;
            case 10:
                f.world.networkChanged({ offline: r.chance(0.5) });
                return;
            default: {
                const [request] = this.late.splice(r.upTo(this.late.length), 1);
                await request?.().catch(() => {});
                return f.world.quiet();
            }
        }
    }

    private async reopen(): Promise<void> {
        const { f } = this;
        do {
            f.tab.kill();
            f.tab = f.world.tab();
            this.jinx();
            f.device = f.open(f.tab);
            await f.world.attempt(f.tab, async () => {
                await f.device.start();
                f.engine = await f.device.engine(f.person);
            });
        } while (f.tab.dead);
    }

    /** Opens the store. False if the tab ended meanwhile. */
    private async unlocked(): Promise<boolean> {
        const { f } = this;
        for (let tries = 0; !f.tab.dead && !f.vault.unlocked && tries < 5; tries++) {
            const end = await f.world.attempt(f.tab, () => f.vault.unlock(goodPin));
            if (typeof end === 'object') expect(isCode(end.error, 'storage_full')).toBe(true);
        }
        return !f.tab.dead && f.vault.unlocked;
    }

    private async record(): Promise<void> {
        if (!(await this.unlocked())) return;
        const { r, f } = this;
        const files: Record<string, Buffer> = {};
        for (let i = r.upTo(4); i > 0; i--) files[`${i}.jpg`] = randomBytes(r.pick([0, 10, 5000, 300_000]));
        if (r.chance(0.1)) files['video.mp4'] = randomBytes(1_500_000);
        const xml = `<data>${r.upTo(1e9)}${r.chance(0.1) ? 'x'.repeat(900_000) : ''}</data>`;
        const instance = `uuid:${crypto.randomUUID()}`;
        const earlier = r.chance(0.2) ? r.pick(this.records) : undefined;
        const end = await f.world.attempt(f.tab, async () => {
            const { records } = f.vault;
            const known = earlier && (await records.open(earlier.id)).summary;
            const corrects = known?.mayCorrect;
            const form = r.pick(['form-1', 'form-1', 'form-2']);
            const id = await records.create({
                form: corrects ? known.form : form,
                version: `${corrects ? known.form : form}-v1`,
                instance,
                xml,
                title: 'x',
                ...(corrects && { corrects: known.id }),
            });
            for (const [name, data] of Object.entries(files)) {
                await f.vault.files.add(id, name, 'image/jpeg', new Blob([new Uint8Array(data)]));
            }
            const hashes = Object.fromEntries(Object.entries(files).map(([n, d]) => [n, sha256(d)]));
            // A correction has the files of the record it corrects, whether they go again or not.
            const all = { ...(corrects && earlier?.files), ...hashes };
            const expected: Expected = { id, instance, xml, files: all, promised: false };
            this.records.push(expected);
            await f.engine.finalise(id);
            expected.promised = true;
        });
        // The auto-lock may come in between, and the disk may be full. Nothing else may happen.
        if (typeof end === 'object' && !isCode(end.error, 'storage_full', 'locked')) throw end.error;
    }

    private async draft(): Promise<void> {
        if (!(await this.unlocked())) return;
        const { f, r } = this;
        const xml = `<draft>${r.upTo(1e9)}</draft>`;
        const end = await f.world.attempt(f.tab, async () => {
            const { records } = f.vault;
            const id = await records.create({
                form: 'form-1',
                version: 'form-1-v1',
                instance: 'x',
                xml: '',
                title: '',
            });
            await records.save(id, { xml, title: '' });
            this.drafts.set(id, xml);
        });
        if (typeof end === 'object' && !isCode(end.error, 'storage_full', 'locked')) throw end.error;
    }

    /** What must be true at every moment. Looks at the store as an onlooker, not as the app. */
    private async check(): Promise<void> {
        const { f } = this;
        const onlooker = f.world.tab();
        const device = f.open(onlooker);
        const { db } = (await onlooker.do(() => device.engine(f.person))).vault;
        const now = await onlooker.do(() =>
            db.read(['records', 'outbox', 'sealed'], async (tx) => ({
                records: await tx.objectStore('records').getAll(),
                outbox: await tx.objectStore('outbox').getAll(),
                pieces: await tx.objectStore('sealed').getAllKeys(),
            })),
        );
        onlooker.kill();
        const { server } = f;
        expect(new Set(server.stored).size).toBe(server.stored.length);
        for (const { id, instance, promised } of this.records) {
            const row = now.records.find((x) => x.id === id);
            const waiting = now.outbox.some((p) => p.instance === instance);
            if (promised) expect(['final', 'sent']).toContain(row?.state);
            if (row?.state === 'final') expect(waiting).toBe(true);
            if (row?.state === 'sent') expect([server.records.has(instance), waiting]).toEqual([true, false]);
            if (row?.state === 'draft')
                expect([server.records.has(instance), waiting]).toEqual([false, false]);
        }
        for (const p of now.outbox) {
            for (const [i, part] of p.parts.entries()) {
                const here = now.pieces.filter(([id, n]) => id === p.id && n === i).length;
                expect(here).toBe(Math.ceil(part.size / (1 << 20)));
            }
        }
    }

    /** The bad luck ends. Now everything must arrive by itself or at the press of a button. */
    private async end(): Promise<void> {
        const { f } = this;
        this.calm = true;
        for (const request of this.late.splice(0)) await request().catch(() => {});
        f.world.networkChanged({ offline: false });
        await this.reopen();
        expect(await this.unlocked()).toBe(true);
        const drafts = await f.do(() => f.vault.records.list('draft'));
        for (const { id } of drafts) {
            const r = this.records.find((x) => x.id === id);
            const wanted = this.drafts.get(id);
            if (wanted) expect((await f.do(() => f.vault.records.open(id))).xml).toBe(wanted);
            // Finishing it failed before; the person tries again.
            if (r) await f.do(() => f.engine.finalise(id));
        }
        for (const id of this.drafts.keys()) expect(drafts.some((d) => d.id === id)).toBe(true);
        await f.sync();
        await this.check();
        expect(f.state).toMatchObject({ unsent: 0, attention: 0, error: null });
        const { server } = f;
        for (const { instance, xml, files } of this.records) {
            const got = server.records.get(instance);
            expect(got?.xml).toBe(xml);
            expect(Object.fromEntries(got?.files.map((x) => [x.name, sha256(x.bytes)]) ?? [])).toEqual(files);
        }
        expect(server.records.size).toBe(this.records.length);
        const [device] = server.devices.values();
        expect(new Set(device?.seqs).size).toBe(device?.seqs.length);
        const left = await f.do(() => f.vault.db.read(['sealed'], (tx) => tx.objectStore('sealed').count()));
        expect(left).toBe(0);
        f.tab.kill();
    }
}

const seeds = process.env.FAULT_SEED
    ? [Number(process.env.FAULT_SEED)]
    : Array.from({ length: Number(process.env.FAULT_RUNS ?? 12) }, (_, i) => i + 1);

describe('with random faults every finished record arrives exactly once and is never lost', () => {
    it.each(seeds)(
        'seed %d',
        async (seed) => {
            const { sent } = await Story.play(seed);
            expect(sent).toBeGreaterThan(0);
        },
        120_000,
    );
});
