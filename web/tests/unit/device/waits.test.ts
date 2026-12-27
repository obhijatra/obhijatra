// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// How long something waits after a failure (contracts/osp-v1.md, section 8): never for hours while the
// line works, and longer and longer while the server is in trouble.
import { randomBytes } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { Field, type Net, answer, at, loseAnswer, noNetwork } from './field';
import { goodPin } from './shared/place';
import type { Tab } from './world';

const minute = 60_000;
const hour = 60 * minute;

/** Notes how much each piece of a file has. */
function weigh(f: Field): number[] {
    const sizes: number[] = [];
    f.between(
        at('PATCH', '/packages/', (next) => (tab, url, init) => {
            sizes.push((init.body as Uint8Array).length >> 10);
            return next(tab, url, init);
        }),
    );
    return sizes;
}

const uploads = (f: Field) => f.server.log.filter((l) => /^(POST|PATCH) .*\/packages/.test(l)).length;

/** Requests are broken in this way. */
type Break = (next: Net) => Net;
const cut: Break = () => noNetwork;
const proxyFault: Break = () => async () => answer(502, 'Bad Gateway');
const tooSlow: Break = () => async () => answer(408, { code: 'too_slow' });

const bytesPerMs = 7.5; // 60 kbit/s
const slowBody = (tab: Tab, bytes: Uint8Array) => {
    let at = 0;
    const pull = async (c: ReadableStreamDefaultController) => {
        const piece = bytes.subarray(at, (at += 1 << 16));
        if (piece.length === 0) return c.close();
        await tab.sleep(piece.length / bytesPerMs);
        c.enqueue(piece);
    };
    return new ReadableStream({ pull }, { highWaterMark: 0 });
};

/** A line that takes its time for everything, and on which every so many-th exchange of files breaks. */
function poorLine(f: Field, how: Break, every: number): void {
    f.between((next) => async (tab, url, init) => {
        if (url.endsWith('/hello')) return next(tab, url, init);
        await f.world.slowly(tab, ((init.body as Uint8Array | null)?.length ?? 0) / bytesPerMs);
        const given = await next(tab, url, init);
        const body = new Uint8Array(await given.arrayBuffer());
        return new Response(body.length > 0 ? slowBody(tab, body) : null, given);
    });
    let asked = 0;
    f.between((next) => (tab, url, init) => {
        const files = /\/(packages|blobs)/.test(url);
        return (files && ++asked % every === 0 ? how(next) : next)(tab, url, init);
    });
}

/** Lets time pass while somebody uses the app, or the store would be locked. */
async function inUse(f: Field, ms: number): Promise<void> {
    for (let left = ms; left > 0; left -= 5 * minute) {
        f.tab.act('used');
        await f.world.pass(Math.min(left, 5 * minute));
    }
}

/** Lets time pass until it is so, and says how much of it did. */
async function timeUntil(f: Field, isSo: () => boolean | Promise<boolean>): Promise<number> {
    const start = f.world.now;
    while (!(await isSo()) && f.world.now - start < 6 * hour) {
        await inUse(f, 5 * minute);
    }
    return f.world.now - start;
}

describe('on a slow line that breaks now and then', () => {
    it.each([
        ['the connection is cut', cut],
        ['answers get lost', loseAnswer],
        ['something on the way fails', proxyFault],
        ['a request takes too long', tooSlow],
    ])(
        'no record waits for hours when %s',
        async (_, how) => {
            const f = await Field.ready();
            f.world.network = noNetwork;
            for (let i = 0; i < 16; i++) await f.record({ files: { 'photo.jpg': randomBytes(150_000) } });
            f.direct();
            poorLine(f, how, 5);
            await f.reopen({ unlock: true });
            expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(2 * hour);
            expect(f.server.records.size).toBe(16);
        },
        120_000,
    );

    it('neither does a record with one large file, whose pieces fail on the way', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        await f.record({ files: { 'video.mp4': randomBytes(6 << 20) } });
        f.direct();
        poorLine(f, proxyFault, 4);
        await f.reopen({ unlock: true });
        expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(3 * hour);
    }, 60_000);

    it.each([
        ['the connection is cut', cut],
        ['something on the way fails', proxyFault],
    ])(
        'neither do the files of forms, nor records behind them, when %s',
        async (_, how) => {
            const f = await Field.ready();
            const files = Array.from({ length: 8 }, () => f.server.addFile(randomBytes(250_000)));
            const attachments = files.map((x, i) => ({ name: `${i}.jpg`, type: 'image/jpeg', ...x }));
            f.server.addForm('form-2', { attachments });
            poorLine(f, how, 3);
            await f.reopen({ unlock: true });
            const ready = async () =>
                (await f.do(() => f.vault.library.form('form-2')))?.ready === 'form-2-v1';
            expect(await timeUntil(f, ready)).toBeLessThan(2 * hour);
        },
        60_000,
    );
});

describe('on a line that carries no request for longer than 30 seconds', () => {
    /** At 60 kbit/s about 220 KB get through in one request. */
    function impatient(f: Field, how: Break, perMs = bytesPerMs): void {
        const longest = 30_000;
        f.between((next) => async (tab, url, init) => {
            const needs = ((init.body as Uint8Array | null)?.length ?? 0) / perMs;
            await f.world.slowly(tab, Math.min(needs, longest));
            return (needs > longest ? how(next) : next)(tab, url, init);
        });
    }
    const long = () => randomBytes(5000).toString('hex');

    it.each([
        ['the connection is cut', cut, 20],
        ['the server loses patience', tooSlow, 20],
        // It looks like a fault of the server, which one of the records may cause, so each goes alone.
        ['something on the way loses patience', () => async () => answer(504, 'Gateway Time-out'), 45],
    ] as const)(
        'many records arrive, although one request with all of them is too much, when %s',
        async (_, how, most) => {
            const f = await Field.ready();
            f.world.network = noNetwork;
            for (let i = 0; i < 40; i++) await f.record({ xml: `<data><name>${long()}</name></data>` });
            f.direct();
            impatient(f, how);
            await f.reopen({ unlock: true });
            const start = uploads(f);
            expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(hour);
            expect(f.server.records.size).toBe(40);
            expect(uploads(f) - start).toBeLessThan(most);
        },
        60_000,
    );

    it('a large photo arrives, and holds up no record that is finished meanwhile', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        await f.record({ files: { 'photo.jpg': randomBytes(2_500_000) } });
        f.direct();
        impatient(f, cut);
        await f.reopen({ unlock: true });
        for (let i = 0; i < 4; i++) {
            await inUse(f, 20 * minute);
            const { instance } = await f.record();
            const waited = await timeUntil(f, () => f.server.records.has(instance));
            expect(waited).toBeLessThanOrEqual(10 * minute);
        }
        expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(2 * hour);
    }, 60_000);
});

it('does not send again and again what a very slow line cannot carry', async () => {
    const f = await Field.ready();
    f.world.network = noNetwork;
    await f.record({ files: { 'photo.jpg': randomBytes(1_000_000) } });
    f.direct();
    const sizes = weigh(f);
    // 27 kbit/s, and whatever takes longer than 30 seconds is cut off.
    f.between((next) => async (tab, url, init) => {
        const needs = ((init.body as Uint8Array | null)?.length ?? 0) / 3.4;
        await f.world.slowly(tab, Math.min(needs, 30_000));
        if (needs > 30_000) sizes.push(-1);
        return (needs > 30_000 ? noNetwork : next)(tab, url, init);
    });
    await f.reopen({ unlock: true });
    expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(hour);
    expect(sizes.filter((x) => x > 0).length).toBeLessThan(20);
    expect(sizes.filter((x) => x < 0).length).toBeLessThan(6);
}, 60_000);

/**
 * A line with this many bytes in a millisecond, on which no request may take longer than so many seconds. Notes the
 * sizes in KiB, and those that were cut off below zero.
 */
function short(f: Field, perMs: number, seconds: number): number[] {
    const sizes: number[] = [];
    f.between((next) => async (tab, url, init) => {
        const size = (init.body as Uint8Array | null)?.length ?? 0;
        const lost = size / perMs > seconds * 1000;
        if (size > 0) sizes.push(Math.round(size / 1024) * (lost ? -1 : 1));
        await f.world.slowly(tab, Math.min(size / perMs, seconds * 1000));
        return (lost ? noNetwork : next)(tab, url, init);
    });
    return sizes;
}

it('sends a record in a piece of its own when it is too much together with what is said about it', async () => {
    const f = await Field.ready();
    f.world.network = noNetwork;
    // Sealed about 57 KB, which would be 78 KB in one request with the manifest.
    await f.record({ xml: `<data><name>${randomBytes(28_000).toString('hex')}</name></data>` });
    for (let i = 0; i < 3; i++) await f.record();
    f.direct();
    // 20 kbit/s: 75 KB get through.
    const sizes = short(f, 2.5, 30);
    await f.reopen({ unlock: true });
    expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(hour);
    expect(sizes.filter((x) => x < 0).length).toBeLessThan(4);
}, 60_000);

it('gets a photo through when the app is only opened for three minutes at a time', async () => {
    const f = await Field.ready();
    f.world.network = noNetwork;
    await f.record({ files: { 'photo.jpg': randomBytes(1_000_000) } });
    f.direct();
    // 32 kbit/s: 100 KB get through.
    const sizes = short(f, 4, 25);
    let sittings = 0;
    do {
        await f.reopen({ unlock: true });
        await inUse(f, 3 * minute);
    } while (f.state.unsent > 0 && ++sittings < 15);
    expect(f.state.unsent).toBe(0);
    expect(sizes.filter((x) => x < 0).length).toBeLessThan(6);
}, 60_000);

it('sends large pieces again soon after a poor line was left for a good one', async () => {
    const f = await Field.ready();
    f.world.network = noNetwork;
    await f.record({ files: { 'video.mp4': randomBytes(12 << 20) } });
    f.direct();
    short(f, 4, 25);
    await f.reopen({ unlock: true });
    await inUse(f, 5 * minute);
    f.direct();
    f.world.networkChanged();
    await f.fast();
    const sizes = weigh(f);
    await inUse(f, minute);
    expect(f.state.unsent).toBe(0);
    expect(sizes.length).toBeLessThan(15);
}, 60_000);

it('fetches a large file of a form in smaller pieces from a line that cuts long answers', async () => {
    const f = await Field.ready();
    const file = f.server.addFile(randomBytes(3 << 20));
    f.server.addForm('form-2', { attachments: [{ name: 'film.mp4', type: 'video/mp4', ...file }] });
    const asked: number[] = [];
    f.between(
        at('GET', '/blobs/', (next) => (tab, url, init) => {
            const [from = 0, to = 0] = (new Headers(init.headers).get('Range')?.match(/\d+/g) ?? []).map(
                Number,
            );
            const size = to - from + 1;
            asked.push(Math.round(size / 1024) * (size > 300_000 ? -1 : 1));
            return (size > 300_000 ? noNetwork : next)(tab, url, init);
        }),
    );
    await f.reopen({ unlock: true });
    const ready = async () => (await f.do(() => f.vault.library.form('form-2')))?.ready === 'form-2-v1';
    expect(await timeUntil(f, ready)).toBeLessThan(hour);
    // Each one that is lost is followed by half as much.
    expect(asked.filter((x) => x < 0)).toEqual([-2560, -1280, -640]);
}, 60_000);

it('sends other files in large pieces after the server has refused one as too large', async () => {
    const f = await Field.ready();
    await f.fast();
    const sizes = weigh(f);
    const refuse = at('PATCH', '/packages/', () => async () => answer(413, { code: 'too_large' }));
    f.between(refuse);
    await f.record({ files: { 'photo.jpg': randomBytes(6 << 20) } });
    await f.world.pass(20_000);
    expect(f.state).toMatchObject({ unsent: 1, error: 'refused' });
    f.direct();
    const later = weigh(f);
    await f.record({ files: { 'photo.jpg': randomBytes(6 << 20) } });
    expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(hour);
    expect(sizes).toEqual([]);
    expect(Math.max(...later)).toBe(4096);
    expect(later.length).toBeLessThan(8);
}, 60_000);

it('gets a photo past a proxy that takes at most 1 MiB', async () => {
    const f = await Field.ready();
    f.world.network = noNetwork;
    await f.record({ files: { 'photo.jpg': randomBytes(5_000_000) } });
    f.direct();
    f.between((next) => async (tab, url, init) => {
        const size = (init.body as Uint8Array | null)?.length ?? 0;
        await f.world.slowly(tab, size / 500); // 4 Mbit/s
        return size > 1 << 20 ? answer(413, 'Request Entity Too Large') : next(tab, url, init);
    });
    await f.reopen({ unlock: true });
    expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThanOrEqual(15 * minute);
}, 60_000);

it('sends finished records while the server cannot give news', async () => {
    const f = await Field.ready();
    let asked = 0;
    f.between(
        at('GET', '/pull', () => async () => {
            asked++;
            return answer(502, 'Bad Gateway');
        }),
    );
    // Wanted from the beginning, so that a long wait for them is there when the records are finished.
    await f.reopen({ unlock: true });
    for (let i = 0; i < 4; i++) {
        await inUse(f, 40 * minute);
        const { instance } = await f.record();
        await f.world.pass(2 * minute);
        expect(f.server.records.has(instance)).toBe(true);
    }
    // The news themselves are asked for less and less.
    expect(asked).toBeGreaterThan(5);
    expect(asked).toBeLessThan(15);
}, 60_000);

describe('news', () => {
    it('that come page by page arrive, although something on the way fails after each', async () => {
        const f = await Field.ready();
        for (let i = 0; i < 32; i++) f.server.addForm(`news-${i}`);
        f.server.largestPage = 1;
        let asked = 0;
        f.between(
            at('GET', '/pull', (next) => async (tab, url, init) => {
                const fails = ++asked % 2 === 0;
                return fails ? answer(504, 'Gateway Time-out') : next(tab, url, init);
            }),
        );
        await f.reopen({ unlock: true });
        const all = async () => (await f.do(() => f.vault.library.forms())).length === 33;
        expect(await timeUntil(f, all)).toBeLessThan(2 * hour);
    }, 60_000);

    it('are asked for again within two minutes when the first tries fail', async () => {
        const f = await Field.ready();
        f.server.addForm('form-2');
        f.between(at('GET', '/pull', proxyFault));
        await f.reopen({ unlock: true });
        await f.world.pass(5000);
        f.direct();
        expect(f.state).toMatchObject({ error: 'server_error' });
        expect(f.state.nextTry - f.world.now).toBeGreaterThan(5000);
        await f.world.pass(2 * minute);
        expect(f.state).toMatchObject({ error: null, nextTry: 0 });
        expect((await f.do(() => f.vault.library.forms())).length).toBe(2);
    }, 20_000);
});

describe('a server in trouble is asked less and less', () => {
    it('when it takes no files, although everything else works', async () => {
        const f = await Field.ready();
        let tries = 0;
        f.between(
            at('PATCH', '/packages/', () => async () => {
                tries++;
                return answer(503, { code: 'busy' });
            }),
        );
        await f.record({ files: { 'photo.jpg': randomBytes(300_000) } });
        // News come all the time, and are no reason to try the file again.
        for (let i = 1; i <= 48; i++) {
            if (i % 6 === 0) f.server.addForm(`news-${i}`);
            f.tab.act('used'); // or the store is locked, and no news come
            await f.world.pass(5 * minute);
        }
        expect(f.state).toMatchObject({ unsent: 1, error: 'busy' });
        expect((await f.do(() => f.vault.library.forms())).length).toBe(9);
        expect(tries).toBeGreaterThan(4);
        expect(tries).toBeLessThan(12);
    }, 60_000);

    it('when it throws a file away each time it is complete', async () => {
        const f = await Field.ready();
        const size = 400_000;
        let thrownAway = 0;
        f.between(
            at('PATCH', '/packages/', () => async (_tab, _url, init) => {
                const from = Number(new Headers(init.headers).get('Upload-Offset'));
                const have = from + (init.body as Uint8Array).length;
                if (have < size) return answer(200, { have, state: 'incomplete' });
                thrownAway++;
                return answer(200, { have: 0, state: 'incomplete' });
            }),
        );
        await f.record({ files: { 'photo.jpg': randomBytes(size) } });
        await f.world.pass(4 * hour);
        expect(f.state.unsent).toBe(1);
        expect(thrownAway).toBeGreaterThan(4);
        expect(thrownAway).toBeLessThan(12);
    }, 60_000);
});

describe('a long wait ends', () => {
    /** For hours the checks get through and nothing else does. */
    const longWait = async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { instance } = await f.record();
        f.direct();
        f.between(at('POST', '/packages', proxyFault));
        await f.reopen({ unlock: true });
        await f.world.pass(100 * minute);
        expect(f.state.nextTry - f.world.now).toBeGreaterThan(20 * minute);
        return { f, arrived: () => f.server.records.has(instance) };
    };

    it('when the app is opened on a network that works', async () => {
        const { f, arrived } = await longWait();
        f.direct();
        await f.reopen({ unlock: true });
        await f.world.pass(minute);
        expect(f.state.connection).toBe('fair');
        expect(arrived()).toBe(true);
    }, 20_000);

    it('when checks get through again, although nobody reports another network', async () => {
        const { f, arrived } = await longWait();
        f.world.network = noNetwork;
        await f.world.pass(6 * minute);
        expect(f.state.connection).toBe('offline');
        expect(f.state.nextTry - f.world.now).toBeGreaterThan(16 * minute);
        f.direct();
        // What failed before counts for 10 minutes.
        await f.world.pass(15 * minute);
        expect(arrived()).toBe(true);
    }, 20_000);

    it('but not because the uploads themselves made the connection look bad', async () => {
        const { f, arrived } = await longWait();
        const before = uploads(f);
        const { nextTry } = f.state;
        await f.world.pass(nextTry - f.world.now - minute);
        expect([uploads(f), arrived()]).toEqual([before, false]);
    }, 20_000);
});

it('goes on checking the connection while it waits after a long exchange that broke', async () => {
    const f = await Field.ready();
    await f.reopen({ unlock: false });
    await f.world.pass(minute);
    // News come in drop by drop for longer than the time between two checks, and never to an end.
    f.between(
        at('GET', '/pull', () => async (tab) => {
            let drops = 0;
            const pull = async (c: ReadableStreamDefaultController) => {
                await tab.sleep(20_000);
                if (++drops > 20) c.error(new TypeError('connection reset'));
                else c.enqueue(new Uint8Array(1));
            };
            return new Response(new ReadableStream({ pull }, { highWaterMark: 0 }));
        }),
    );
    let checks = 0;
    f.between(
        at('GET', '/hello', (next) => (...args) => {
            checks++;
            return next(...args);
        }),
    );
    await f.do(() => f.vault.unlock(goodPin));
    const waits = () => f.state.activity === 'idle' && f.state.nextTry - f.world.now > 14 * minute;
    while (!waits()) await f.world.pass(minute);
    checks = 0;
    await f.world.pass(13 * minute);
    expect(checks).toBeGreaterThanOrEqual(6);
    expect(f.state).toMatchObject({ connection: 'fair', error: 'no_connection', activity: 'idle' });
}, 30_000);
