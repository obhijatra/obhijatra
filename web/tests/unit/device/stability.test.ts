// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import vectors from '../../../../contracts/vectors/stability.json';
import { DeviceError } from '@/device/errors';
import { Monitor } from '@/device/stability/monitor';
import { type Connection, type Samples, judge, speedOf } from '@/device/stability/stability';
import { allowed } from '@/device/sync/allowed';
import { Pace, PageSize, waitAfter } from '@/device/sync/pace';
import type { SizeState } from '@/device/vault/schema';
import { World } from './world';

describe('contracts/vectors/stability.json', () => {
    it('has enough cases', () => expect(vectors.cases.length).toBeGreaterThanOrEqual(60));

    it.each(vectors.cases.map((v) => [v.name, v] as const))('%s', (_name, v) => {
        const input = v.input as Samples;
        const before = structuredClone(input);
        expect(judge(input)).toBe(v.result);
        expect(input).toEqual(before);
    });
});

describe('speed', () => {
    it('follows the formula of the contract', () => {
        const at = (ago: number, bytes: number, ms: number) => ({ at: 1000 - ago, bytes, ms });
        expect(speedOf([at(3, 1e6, 8000), at(2, 1e6, 4000), at(1, 1e6, 2000)], 1000)).toBe(
            0.5 * (0.5 * 1000 + 0.5 * 2000) + 0.5 * 4000,
        );
        expect(speedOf([], 1000)).toBe(0);
    });
});

describe('the connection check', () => {
    function setUp(probe: () => Promise<boolean>) {
        const world = new World();
        const tab = world.tab();
        const seen: Connection[] = [];
        const monitor = new Monitor(tab, probe);
        monitor.subscribe((c) => seen.push(c));
        return { world, tab, monitor, seen };
    }

    it('sends three probes, 1.5 seconds apart', async () => {
        const times: number[] = [];
        const { world, tab, monitor, seen } = setUp(async () => {
            times.push(world.now);
            return true;
        });
        const start = world.now;
        expect(monitor.connection).toBe('checking');
        expect(await tab.do(() => monitor.check())).toBe('fair');
        expect(times.map((t) => t - start)).toEqual([0, 1500, 3000]);
        expect(seen).toEqual(['fair']);
    });

    it('sends them once when asked twice', async () => {
        let count = 0;
        const { tab, monitor } = setUp(async () => ++count > 0);
        await tab.do(() => Promise.all([monitor.check(), monitor.check()]));
        expect(count).toBe(3);
    });

    it('does not count the answer of a login page, an error or a slow answer', async () => {
        const login = setUp(async () => false);
        expect(await login.tab.do(() => login.monitor.check())).toBe('offline');
        const broken = setUp(() => Promise.reject(new Error('no route')));
        expect(await broken.tab.do(() => broken.monitor.check())).toBe('offline');
        const slow = setUp(async () => {
            await slow.tab.sleep(8001);
            return true;
        });
        expect(await slow.tab.do(() => slow.monitor.check())).toBe('offline');
    });

    it('sends nothing while the system says that there is no network', async () => {
        let count = 0;
        const { world, tab, monitor } = setUp(async () => ++count > 0);
        world.facts = { offline: true };
        expect(await tab.do(() => monitor.check())).toBe('offline');
        expect(count).toBe(0);
    });

    it('becomes good with transfers and forgets them on another network', async () => {
        const { world, tab, monitor, seen } = setUp(async () => true);
        await tab.do(() => monitor.check());
        monitor.transfer(world.now, 1000, 1);
        expect(monitor.speed).toBe(0);
        monitor.transfer(world.now, 1 << 20, 4096);
        monitor.transfer(world.now, 1 << 20, 4096);
        expect(monitor.connection).toBe('good');
        expect(monitor.speed).toBe(2048);
        monitor.networkChanged();
        expect(monitor.connection).toBe('checking');
        expect(monitor.speed).toBe(0);
        expect(seen).toEqual(['fair', 'good', 'checking']);
    });

    it('says so as soon as requests fail', async () => {
        const { world, tab, monitor } = setUp(async () => true);
        await tab.do(() => monitor.check());
        monitor.request(world.now, false);
        expect(monitor.connection).toBe('fair');
        monitor.request(world.now, false);
        expect(monitor.connection).toBe('weak');
        monitor.request(world.now, false);
        monitor.request(world.now, false);
        expect(monitor.connection).toBe('offline');
    });
});

describe('what may happen', () => {
    const c = (connection: Connection, manual = false, holdFiles = false) => ({
        connection,
        manual,
        holdFiles,
    });

    it.each([
        // connection, answers, small files, large files; then the same after "Send now"
        ['offline', 'no', 'no', 'no'],
        ['checking', 'no', 'no', 'no'],
        ['weak', 'no', 'no', 'no'],
        ['fair', 'yes', 'yes', 'trickle'],
        ['good', 'yes', 'yes', 'yes'],
    ] as const)('%s', (connection, data, small, large) => {
        expect(allowed('data', c(connection))).toBe(data);
        expect(allowed('small_file', c(connection))).toBe(small);
        expect(allowed('large_file', c(connection))).toBe(large);
        for (const cargo of ['data', 'small_file', 'large_file'] as const) {
            expect(allowed(cargo, c(connection, true))).toBe('yes');
        }
    });

    it('keeps large files, but nothing else, for Wi-Fi if the administrator wants that', () => {
        expect(allowed('data', c('good', false, true))).toBe('yes');
        expect(allowed('small_file', c('good', false, true))).toBe('yes');
        expect(allowed('large_file', c('good', true, true))).toBe('no');
    });
});

describe('sizes and waits', () => {
    it('aims at ten seconds per chunk, between 64 KiB and 4 MiB', () => {
        let speed = 0;
        const pace = new Pace({ elapsed: () => 0, now: () => 0 }, () => speed);
        expect(pace.chunk).toBe(256 << 10);
        for (const [kbits, chunk] of [
            [1, 64 << 10],
            [100, 122 << 10],
            [1024, 1250 << 10],
            [100_000, 4 << 20],
        ] as const) {
            speed = kbits;
            expect(pace.chunk).toBe(chunk);
        }
    });

    const minute = 60_000;
    const lost = new DeviceError('no_connection');
    /** Requests over a line of 100 Mbit/s, unless told otherwise. */
    const line = () => {
        let now = 0;
        const kept: SizeState[] = [];
        const env = { elapsed: () => now, now: () => now };
        const open = () =>
            new Pace(
                env,
                () => 100_000,
                (sizes) => kept.push(sizes),
            );
        const pace = open();
        const fail = (e: DeviceError, size = pace.chunk) => pace.begin(size).failed(e);
        const pass = (tookMs = 100, size = pace.chunk) => {
            const under = pace.begin(size);
            now += tookMs;
            under.passed();
            return pace.chunk;
        };
        /** The app was closed and is opened again. */
        const again = () => {
            const next = open();
            next.remember(kept.at(-1) as SizeState);
            return next;
        };
        return { pace, fail, pass, again, kept, wait: (ms: number) => (now += ms) };
    };
    const refused = (status: number) => new DeviceError('server_error', { status });

    it('halves the chunk after each one that is lost, and what is smallest stays', () => {
        const { pace, fail } = line();
        for (const next of [2 << 20, 1 << 20, 512 << 10, 256 << 10, 128 << 10, 64 << 10, 64 << 10]) {
            fail(lost);
            expect(pace.chunk).toBe(next);
        }
    });

    it('takes larger chunks step by step, and for 15 minutes none as large as the one that was lost', () => {
        const { fail, pass, wait } = line();
        for (let i = 0; i < 6; i++) fail(lost);
        fail(lost, 1000); // which says nothing about the size
        // The smallest that was lost had 128 KiB.
        for (let i = 0; i < 5; i++) expect(pass()).toBe(64 << 10);
        wait(15 * minute);
        expect(pass(100, 1000)).toBe(64 << 10);
        // 64 KiB in 8 seconds: twice as much would take too long.
        expect(pass(8000)).toBe(64 << 10);
        expect(pass(4000)).toBe(128 << 10);
        expect(pass()).toBe(256 << 10);
        fail(lost);
        expect(pass()).toBe(128 << 10);
        wait(15 * minute);
        for (const next of [256 << 10, 512 << 10, 1 << 20, 2 << 20, 4 << 20, 4 << 20])
            expect(pass()).toBe(next);
    });

    it('goes on after the app was closed with what it knows, and stores nothing while nothing is learnt', () => {
        const { fail, pass, again, kept, wait } = line();
        pass();
        expect(kept).toEqual([]);
        for (let i = 0; i < 5; i++) fail(lost);
        expect(kept).toHaveLength(5);
        const next = again();
        expect(next.chunk).toBe(128 << 10);
        next.begin(128 << 10).passed();
        expect(next.chunk).toBe(128 << 10);
        wait(15 * minute);
        next.begin(128 << 10).passed();
        expect(next.chunk).toBe(256 << 10);
        // The clock was set back by a day.
        for (let i = 0; i < 2; i++) next.begin(256 << 10).failed(lost);
        wait(-24 * 60 * minute);
        next.begin(128 << 10).passed();
        expect(next.chunk).toBe(256 << 10);
    });

    it('tries larger chunks at once on another network, but step by step', () => {
        const { pace, fail, pass } = line();
        for (let i = 0; i < 6; i++) fail(lost);
        expect(pass()).toBe(64 << 10);
        pace.networkChanged();
        expect(pace.chunk).toBe(64 << 10);
        for (const next of [128 << 10, 256 << 10, 512 << 10]) expect(pass()).toBe(next);
    });

    it('asks for as many items as the line carries, also when those of the next list are larger', () => {
        const mostBytes = 75_000;
        const ask = new PageSize(100);
        const lost = (pages: number, itemBytes: number) => {
            let n = 0;
            for (let i = 0; i < pages; i++) {
                if (ask.items * itemBytes <= mostBytes) ask.passed();
                else {
                    n++;
                    ask.lost();
                }
            }
            return n;
        };
        expect(lost(40, 100)).toBeLessThan(5);
        expect(ask.items).toBeGreaterThan(300);
        // Half as many get through, and what got through before is too much now.
        expect(lost(40, 200)).toBeLessThan(5);
        expect(ask.items).toBeGreaterThan(150);
    });

    it('sends nothing larger again than something on the way lets pass, whatever else gets through', () => {
        const { pace, fail, pass } = line();
        expect(fail(refused(413))).toBe(true);
        expect(fail(refused(413))).toBe(true);
        expect(pass()).toBe(1 << 20);
        for (let i = 0; i < 4; i++) expect(fail(refused(413))).toBe(true);
        expect(pace.chunk).toBe(64 << 10);
        expect(fail(refused(413))).toBe(false);
        expect(fail(refused(500))).toBe(false);
    });

    it('learns nothing better about it from something larger that was turned away', () => {
        const { pace, fail } = line();
        for (let i = 0; i < 6; i++) fail(refused(413));
        expect(pace.chunk).toBe(64 << 10);
        // What is said about a record cannot be cut into pieces.
        expect(fail(refused(413), 240 << 10)).toBe(true);
        expect(pace.chunk).toBe(64 << 10);
    });

    it('takes a file that is too large in the words of the server for no matter of the pieces', () => {
        const { pace, fail } = line();
        expect(fail(new DeviceError('refused', { status: 413, reason: 'too_large' }))).toBe(false);
        expect(pace.chunk).toBe(4 << 20);
    });

    it.each([408, 504])(
        'halves the chunk also when something on the way loses patience with %i',
        (status) => {
            const { pace, fail } = line();
            fail(status === 408 ? new DeviceError('busy', { status }) : refused(status));
            expect(pace.chunk).toBe(2 << 20);
        },
    );

    it('waits 30 seconds, doubling up to 6 hours, spread by 20%', () => {
        expect([1, 2, 3, 10, 11, 5000].map((n) => waitAfter(n, 0.5))).toEqual(
            [30, 60, 120, 15_360, 21_600, 21_600].map((s) => s * 1000),
        );
        expect(waitAfter(1, 0)).toBe(24_000);
        expect(waitAfter(1, 1)).toBe(36_000);
        expect(waitAfter(1, 0.5, 90_000)).toBe(90_000);
        expect(waitAfter(1, 0.5, 1e12)).toBe(6 * 3_600_000);
    });
});
