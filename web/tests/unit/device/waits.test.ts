// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// How long something waits after a failure (contracts/osp-v1.md, section 8): never for hours while the
// line works, and longer and longer while the server is in trouble.
import { randomBytes, randomUUID } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { Field, type Net, answer, at, loseAnswer, noNetwork, times } from './field';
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
    expect(asked.filter((x) => x < 0)).toEqual([-2560, -1280, -640, -320]);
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

describe('records of which the server lacks only files', () => {
    /** How many records each request told the server about. */
    function told(f: Field): number[] {
        const counts: number[] = [];
        f.between(
            at('POST', '/packages', (next) => (tab, url, init) => {
                const { packages } = JSON.parse(Buffer.from(init.body as Uint8Array).toString());
                counts.push(packages.length);
                return next(tab, url, init);
            }),
        );
        return counts;
    }

    /** Six records whose videos wait for Wi-Fi. The server knows what is missing. */
    async function held() {
        const f = await Field.ready();
        await f.do(() => f.vault.setWifiOnly(true));
        f.world.networkChanged({ offline: false, metered: true });
        const records = [];
        for (let i = 0; i < 6; i++)
            records.push(await f.record({ files: { 'v.mp4': randomBytes(1_200_000) } }));
        await f.world.pass(minute);
        expect(f.state).toMatchObject({ unsent: 6, error: null });
        return { f, records };
    }

    it('are not told again with every new record, but once an hour', async () => {
        const { f } = await held();
        const counts = told(f);
        const { instance } = await f.record();
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect(counts).toEqual([1]);
        await inUse(f, 50 * minute);
        expect(counts).toEqual([1]);
        // The server may have lost something, or have it already.
        await inUse(f, 20 * minute);
        expect(counts).toEqual([1, 6]);
    });

    it('go on where they were, and are told again when the server does not know them any more', async () => {
        const { f, records } = await held();
        const counts = told(f);
        const [forgotten] = f.server.packages.keys();
        f.server.packages.delete(forgotten as string);
        f.world.networkChanged();
        await f.world.pass(10 * minute);
        await f.fast();
        await f.world.pass(10 * minute);
        expect(f.state.unsent).toBe(0);
        for (const r of records) expect(f.server.records.has(r.instance)).toBe(true);
        expect(counts).toEqual([1]);
    });

    it('are told again when it is not known what became of the last piece', async () => {
        const { f } = await held();
        const counts = told(f);
        f.world.networkChanged();
        f.between(at('PATCH', '/packages/', times(1, loseAnswer)));
        await f.fast();
        await f.world.pass(10 * minute);
        await f.fast();
        await f.world.pass(10 * minute);
        expect(f.state.unsent).toBe(0);
        expect(counts).toEqual([1]);
    });

    it('are all told again when the office asks for everything once more', async () => {
        const { f } = await held();
        const counts = told(f);
        f.server.order('c-1', { type: 'resend', since: 0 });
        await inUse(f, 11 * minute);
        expect(counts).toEqual([6]);
    });

    it('are all told again when somebody presses "Send now"', async () => {
        const { f } = await held();
        const counts = told(f);
        await f.do(() => f.engine.sendNow());
        expect(counts).toEqual([6]);
    });
});

describe('on a line of 3 KB a second that cuts whatever takes longer than 25 seconds', () => {
    /** Notes how many items were asked for, and those that were cut off below zero. */
    function slow(f: Field): number[] {
        const pages: number[] = [];
        const longest = 25_000;
        f.between((next) => async (tab, url, init) => {
            const up = ((init.body as Uint8Array | null)?.length ?? 0) / 3;
            await f.world.slowly(tab, Math.min(up, longest));
            if (up > longest) throw new TypeError('connection reset');
            const given = await next(tab, url, init);
            const body = await given.arrayBuffer();
            const down = body.byteLength / 3;
            await f.world.slowly(tab, Math.min(down, longest));
            const limit = Number(new URL(url).searchParams.get('limit') ?? 0);
            if (limit > 1) pages.push(down > longest ? -limit : limit);
            if (down > longest) throw new TypeError('connection reset');
            return new Response(body.byteLength > 0 ? body : null, given);
        });
        return pages;
    }

    /** Trees with so much to say about each that 100 of them have 200 KB. */
    const manyTrees = (f: Field, n: number) => {
        const properties = ['tree_name', 'notes'];
        f.server.put('list', 'list-1', { project: 'project-1', name: 'trees', title: 'Trees', properties });
        for (let i = 0; i < n; i++) {
            f.server.put('entity', `row-${i}`, {
                list: 'list-1',
                uuid: randomUUID(),
                label: `Tree ${i}`,
                version: 1,
                owner: '',
                data: { tree_name: `Tree ${i}`, notes: 'x'.repeat(2000) },
            });
        }
    };
    const rows = async (f: Field) => (await f.do(() => f.vault.rows.list('list-1'))).size;

    it('all news arrive, and a photo that waits meanwhile', async () => {
        const f = await Field.ready();
        manyTrees(f, 250);
        f.world.network = noNetwork;
        await f.record({ files: { 'photo.jpg': randomBytes(150_000) } });
        f.direct();
        const pages = slow(f);
        await f.reopen({ unlock: true });
        expect(await timeUntil(f, async () => f.state.unsent === 0 && (await rows(f)) === 250)).toBeLessThan(
            hour,
        );
        // Each that is cut off is followed by half as much, and as much goes again only after some pages.
        expect(pages.filter((n) => n < 0).length).toBeLessThan(5);
        expect(f.state.error).toBeNull();
    }, 60_000);

    it('they arrive also when the app is only opened for a minute at a time', async () => {
        const f = await Field.ready();
        manyTrees(f, 120);
        slow(f);
        let sittings = 0;
        do {
            await f.reopen({ unlock: true });
            await inUse(f, minute);
        } while ((await rows(f)) < 120 && ++sittings < 20);
        expect(await rows(f)).toBe(120);
    }, 60_000);

    it('photos arrive although one of the news is more than the line carries', async () => {
        const f = await Field.ready();
        f.server.put('message', 'm-1', { title: 'News', body: 'x'.repeat(100_000), sent_at: 1 });
        f.world.network = noNetwork;
        await f.record({ files: { 'photo.jpg': randomBytes(150_000) } });
        f.direct();
        slow(f);
        await f.reopen({ unlock: true });
        expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(hour);
        // The news still do not get through, and that is said.
        expect(f.state.error).toBe('no_connection');
    }, 60_000);

    it('and so does a file of more than 1 MiB', async () => {
        const f = await Field.ready();
        f.server.put('message', 'm-1', { title: 'News', body: 'x'.repeat(100_000), sent_at: 1 });
        f.world.network = noNetwork;
        await f.record({ files: { 'photo.jpg': randomBytes(1_100_000) } });
        f.direct();
        slow(f);
        await f.reopen({ unlock: true });
        expect(await timeUntil(f, () => f.state.unsent === 0)).toBeLessThan(2 * hour);
    }, 60_000);
});

describe('on a line that loses requests for news, whatever their size', () => {
    const rows = 20_000;
    it.each([
        ['only the second', (n: number) => n === 2, 30],
        ['one of twenty', (n: number) => n % 20 === 3, 30],
        ['every eighth', (n: number) => n % 8 === 0, 35],
        ['every third', (n: number) => n % 3 === 0, 220],
    ])(
        'a long list comes in large pages all the same: %s',
        async (_, isLost, most) => {
            const f = await Field.ready();
            const properties = ['village'];
            f.server.put('list', 'list-1', {
                project: 'project-1',
                name: 'people',
                title: 'All',
                properties,
            });
            for (let i = 0; i < rows; i++) {
                const data = { village: `Village ${i % 90}` };
                const row = {
                    list: 'list-1',
                    uuid: randomUUID(),
                    label: `Person ${i}`,
                    version: 1,
                    owner: '',
                };
                f.server.put('entity', `row-${i}`, { ...row, data });
            }
            let asked = 0;
            f.between(
                at('GET', '/pull', (next) => async (tab, url, init) => {
                    const lost = isLost(++asked);
                    await f.world.slowly(tab, 500);
                    return (lost ? noNetwork : next)(tab, url, init);
                }),
            );
            await f.reopen({ unlock: true });
            const all = async () => (await f.do(() => f.vault.rows.list('list-1'))).size === rows;
            expect(await timeUntil(f, all)).toBeLessThan(hour);
            expect(asked).toBeLessThanOrEqual(most);
        },
        60_000,
    );
});

describe('large files that wait on a good line', () => {
    /** Four videos of 4 MB to send on a line with so many KB a second. */
    async function withVideos(perSecond = 150) {
        const f = await Field.ready();
        f.world.network = noNetwork;
        for (let i = 0; i < 4; i++) await f.record({ files: { 'video.mp4': randomBytes(4 << 20) } });
        f.direct();
        f.between((next) => async (tab, url, init) => {
            await f.world.slowly(tab, ((init.body as Uint8Array | null)?.length ?? 0) / perSecond);
            return next(tab, url, init);
        });
        const [device] = f.server.devices.values();
        const wipe = () => f.server.order('c-1', { type: 'wipe', records: 'send' }, device?.id);
        return { f, wipe };
    }

    const untilObeyed = async (f: Field) => {
        while (!f.state.locked && f.server.records.size < 4) await f.world.pass(1000);
        expect(f.state.locked).toBe(true);
    };

    it('do not keep an order to wipe back after a request for news was lost', async () => {
        const { f, wipe } = await withVideos();
        f.between(at('GET', '/pull', times(1, cut)));
        wipe();
        await f.reopen({ unlock: true });
        await f.fast();
        await untilObeyed(f);
        expect(f.server.records.size).toBe(0);
        await inUse(f, 10 * minute);
        expect(f.server.records.size).toBe(4);
    }, 60_000);

    it('make way for news that become due in the middle, and then go on', async () => {
        const { f, wipe } = await withVideos();
        await f.reopen({ unlock: true });
        await f.fast();
        while (f.server.records.size < 1) await f.world.pass(1000);
        wipe();
        f.world.now += 5 * minute;
        await untilObeyed(f);
        expect(f.server.records.size).toBeLessThan(3);
        await inUse(f, 10 * minute);
        expect(f.server.records.size).toBe(4);
        expect(f.server.stored).toHaveLength(4);
    }, 60_000);

    /** One of them has arrived, and it is time for news. */
    const inTheMiddle = async (f: Field) => {
        await f.reopen({ unlock: true });
        await f.fast();
        while (f.server.records.size < 1) await f.world.pass(1000);
        f.world.now += 5 * minute;
    };

    it.each([1, 2, 3])(
        'make way also after so many requests for news were lost: %i',
        async (n) => {
            const { f, wipe } = await withVideos(75);
            await inTheMiddle(f);
            wipe();
            f.between(at('GET', '/pull', times(n, cut)));
            await untilObeyed(f);
            expect(f.server.records.size).toBeLessThan(4);
            await inUse(f, 10 * minute);
            expect(f.server.records.size).toBe(4);
        },
        60_000,
    );

    it('go although the line loses every request for news, which is asked for less and less', async () => {
        const { f } = await withVideos();
        await inTheMiddle(f);
        f.between(at('GET', '/pull', cut));
        const asked = whenAsked(f, 'GET', '/pull');
        // They take two minutes on a line that loses nothing.
        await inUse(f, 5 * minute);
        expect(f.server.records.size).toBe(4);
        expect(f.state).toMatchObject({ unsent: 0, error: 'no_connection' });
        await inUse(f, 3 * hour);
        // Still, but not every few minutes.
        const afterAnHour = asked.filter((minutes) => minutes > 60).length;
        expect(afterAnHour).toBeGreaterThan(0);
        expect(afterAnHour).toBeLessThan(7);
    }, 60_000);

    it('all go at one press of "Send now", also when news become due meanwhile', async () => {
        // They take nine minutes, and there may be news every five.
        const { f } = await withVideos(30);
        await f.reopen({ unlock: true });
        await f.do(() => f.engine.sendNow());
        expect(f.server.records.size).toBe(4);
    }, 60_000);

    it('all go at one press of "Send now" although the line loses every request for news', async () => {
        // They wait for Wi-Fi by themselves, so what the press leaves would stay.
        const { f } = await withVideos(30);
        await f.reopen({ unlock: true });
        await f.do(() => f.vault.setWifiOnly(true));
        f.world.networkChanged({ offline: false, metered: true });
        f.between(at('GET', '/pull', cut));
        await f.do(() => f.engine.sendNow({ overMobileData: true }));
        expect(f.server.records.size).toBe(4);
        expect(f.state).toMatchObject({ unsent: 0, error: 'no_connection' });
    }, 60_000);

    it('are no reason to ask twice in one press for a record that the server wants later', async () => {
        // The press takes nine minutes. News come in the middle, and then the files go on.
        const { f } = await withVideos(30);
        const { id } = await f.record({ files: { 'photo.jpg': randomBytes(50_000) } });
        const outbox = await f.do(() =>
            f.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll()),
        );
        const photo = `/packages/${outbox.find((p) => p.record === id)?.id}`;
        const later = async () => answer(429, { code: 'too_many_open' }, { 'Retry-After': '3600' });
        f.between(at('PATCH', photo, () => later));
        const asked = whenAsked(f, 'PATCH', photo);
        await f.reopen({ unlock: true });
        await f.world.pass(minute);
        expect(asked).toHaveLength(1);
        const news = whenAsked(f, 'GET', '/pull');
        await f.do(() => f.engine.sendNow());
        expect(f.server.records.size).toBe(4);
        expect(news.length).toBeGreaterThan(1);
        expect(asked).toHaveLength(2);
        // The next press asks once more.
        await f.do(() => f.engine.sendNow());
        expect(asked).toHaveLength(3);
    }, 60_000);
});

describe('news', () => {
    it('are asked for again by themselves when they were lost after the last record had gone', async () => {
        const f = await Field.ready();
        await f.world.pass(6 * minute);
        const [device] = f.server.devices.values();
        f.server.order('c-1', { type: 'lock' }, device?.id);
        f.between(at('GET', '/pull', times(1, cut)));
        const { instance } = await f.record();
        await f.world.pass(3 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state).toMatchObject({ locked: true, error: null });
    }, 20_000);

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

describe('a check-in that fails', () => {
    const failing = async (status: number, n = Number.POSITIVE_INFINITY) => {
        const f = await Field.ready();
        f.between(
            at(
                'POST',
                '/checkin',
                times(n, () => async () => answer(status, { code: 'internal' })),
            ),
        );
        return { f, asked: whenAsked(f, 'POST', '/checkin') };
    };

    it.each([400, 429, 500, 503])('(%i) holds up neither records nor news', async (status) => {
        const { f, asked } = await failing(status);
        const [device] = f.server.devices.values();
        f.server.order('c-1', { type: 'resend', since: 0 }, device?.id);
        await f.sync();
        // There is a result to tell, and the server is asked less and less whether it can take it.
        await inUse(f, 4 * hour);
        expect(asked.length).toBeGreaterThan(6);
        expect(asked.length).toBeLessThan(12);
        const { instance } = await f.record();
        await f.world.pass(10_000);
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state).toMatchObject({ unsent: 0, error: null, locked: false });
        // Orders come as well.
        f.server.order('c-2', { type: 'lock' }, device?.id);
        await inUse(f, 5 * minute);
        expect(f.state.locked).toBe(true);
    });

    it('is made up for with a later exchange, and is no fault to tell the person', async () => {
        const { f, asked } = await failing(500, 1);
        const [device] = f.server.devices.values();
        const before = device?.checkins.length ?? 0;
        await f.record();
        await f.world.pass(minute);
        expect(asked).toHaveLength(1);
        expect(f.state).toMatchObject({ unsent: 0, error: null, nextTry: 0, lastSync: expect.any(Number) });
        // The app is shown again, and there are no news.
        f.world.now += 5 * minute;
        f.tab.act('shown');
        await f.world.pass(minute);
        expect(device?.checkins.length).toBe(before + 1);
    });

    it('brings the results of orders later', async () => {
        const { f } = await failing(500, 3);
        const [device] = f.server.devices.values();
        f.server.order('c-1', { type: 'resend', since: 0 }, device?.id);
        await f.sync();
        await f.world.pass(15 * minute);
        expect(device?.checkins.at(-1)?.commands).toEqual([{ id: 'c-1', result: 'done' }]);
    });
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

/** The minutes at which something was asked for, counted from now. */
function whenAsked(f: Field, method: string, path: string): number[] {
    const start = f.world.now;
    const asked: number[] = [];
    f.between(
        at(method, path, (next) => (...args) => {
            asked.push((f.world.now - start) / minute);
            return next(...args);
        }),
    );
    return asked;
}

describe('after a request that broke', () => {
    /** The first requests to send something get no answer until the app gives them up. */
    const silent = (f: Field, n: number) =>
        f.between(
            at(
                'POST',
                '/packages',
                times(n, () => (_tab, _url, init) => f.world.silence(init)),
            ),
        );

    it('the next one follows as soon as the wait is over', async () => {
        const f = await Field.ready();
        await f.world.pass(2 * minute);
        silent(f, 2);
        const asked = whenAsked(f, 'POST', '/packages');
        const { instance } = await f.record();
        await f.world.pass(4 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        // Each is given up after half a minute. Then come half a minute and a whole one to wait, and a look at
        // the line, which takes a few seconds.
        const [first = 0, second = 0, third = 0] = asked;
        expect(second - first).toBeLessThan(1.1);
        expect(third - second).toBeLessThan(1.6);
    });

    it('so do news that got no answer twice', async () => {
        const f = await Field.ready();
        await f.world.pass(6 * minute);
        f.between(
            at(
                'GET',
                '/pull',
                times(2, () => (_tab, _url, init) => f.world.silence(init)),
            ),
        );
        const asked = whenAsked(f, 'GET', '/pull');
        f.tab.act('shown');
        await f.world.pass(4 * minute);
        expect(asked).toHaveLength(3);
        const [, second = 0, third = 0] = asked;
        expect(third - second).toBeLessThan(1.6);
    });

    it('a line that is gone is looked at once more, and then every five minutes', async () => {
        const f = await Field.ready();
        await f.world.pass(2 * minute);
        silent(f, 1);
        await f.record();
        await f.world.pass(minute / 2);
        f.between(() => noNetwork);
        const looks = whenAsked(f, 'GET', '/hello');
        await f.world.pass(30 * minute);
        // Three probes each time.
        expect(looks.length / 3).toBeGreaterThanOrEqual(6);
        expect(looks.length / 3).toBeLessThanOrEqual(7);
    });

    it.each([
        ['has asked for four minutes', '240', 4],
        ['has asked for an hour', '3600', 60],
    ])('a server that %s is left in peace, also when the network changes', async (_, seconds, minutes) => {
        const f = await Field.ready();
        await f.world.pass(2 * minute);
        const busy = answer(503, { code: 'busy' }, { 'Retry-After': seconds });
        let asked = 0;
        f.between(
            at('POST', '/packages', () => async () => {
                asked++;
                return busy.clone();
            }),
        );
        await f.record();
        await f.world.pass(minute);
        f.world.networkChanged();
        await f.world.pass((minutes - 1) * minute - minute / 2);
        expect(asked).toBe(1);
        // Whoever presses "Send now" may ask all the same.
        await f.sync();
        expect(asked).toBe(2);
    });

    it('a record that the server wants later waits as long, also when the network changes', async () => {
        const f = await Field.ready();
        await f.world.pass(2 * minute);
        let asked = 0;
        const later = async () => {
            asked++;
            return answer(429, { code: 'too_many_open' }, { 'Retry-After': '3600' });
        };
        f.between(at('PATCH', '/packages/', () => later));
        const { id } = await f.record({ files: { 'photo.jpg': randomBytes(700_000) } });
        await f.world.pass(minute);
        for (let i = 0; i < 5; i++) {
            f.world.networkChanged();
            await inUse(f, 10 * minute);
        }
        expect(asked).toBe(1);
        expect(f.state.progress.get(id)).toMatchObject({ reason: 'too_many_open' });
        // Only that one waits.
        const { instance } = await f.record();
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
        await f.sync();
        expect(asked).toBe(2);
        f.direct();
        await inUse(f, 70 * minute);
        expect(f.state.unsent).toBe(0);
    });

    it('a record that only failed goes at once on another network', async () => {
        const f = await Field.ready();
        await f.world.pass(2 * minute);
        f.server.fail = () => 'busy';
        const { instance } = await f.record();
        await inUse(f, 30 * minute);
        f.server.fail = () => undefined;
        const [waiting] = f.state.progress.values();
        expect((waiting?.nextAt ?? 0) - f.world.now).toBeGreaterThan(minute);
        f.world.networkChanged();
        await f.world.pass(minute / 2);
        expect(f.server.records.has(instance)).toBe(true);
    });
});

describe('an app that stays open and has nothing to send', () => {
    const often = (f: Field, ms: number) => f.do(() => f.vault.setNewsEvery(ms));

    it.each([
        ['every hour, when nobody has chosen', null, 60],
        ['as often as the person wants', 15 * minute, 15],
        ['every five minutes, and no more often', minute, 5],
    ])('looks for news %s', async (_, ms, apart) => {
        const f = await Field.ready();
        if (ms !== null) await often(f, ms);
        const asked = whenAsked(f, 'GET', '/pull');
        await inUse(f, 2.1 * apart * minute);
        expect(asked).toHaveLength(2);
        for (const [i, at] of asked.entries()) {
            // Three questions come first, to see how the line is.
            expect(at - (asked[i - 1] ?? 0)).toBeGreaterThanOrEqual(apart);
            expect(at - (asked[i - 1] ?? 0)).toBeLessThan(apart + 0.2);
        }
        expect(f.state.locked).toBe(false);
    });

    it('shows a new form without being touched, and goes by a new choice at once', async () => {
        const f = await Field.ready();
        await often(f, 24 * hour);
        f.server.addForm('form-2');
        await inUse(f, 70 * minute);
        const forms = async () => (await f.do(() => f.vault.library.forms())).map((x) => x.id);
        expect(await forms()).toEqual(['form-1']);
        await often(f, hour);
        await f.world.pass(minute);
        expect(await forms()).toEqual(['form-1', 'form-2']);
        // It is the same after the app was opened anew.
        await often(f, 15 * minute);
        await f.reopen({ unlock: true });
        expect(await f.do(() => f.vault.newsEvery())).toBe(15 * minute);
    });

    it('looks for what the office orders although it is locked', async () => {
        const f = await Field.ready();
        await f.reopen({ unlock: false });
        await f.world.pass(minute);
        const asked = whenAsked(f, 'GET', '/pull');
        await f.world.pass(150 * minute);
        expect(asked).toHaveLength(2);
    });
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
