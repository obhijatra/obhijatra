// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import vectors from '../../../../contracts/vectors/stability.json';
import { DeviceError } from '@/device/errors';
import { Monitor } from '@/device/stability/monitor';
import { type Connection, type Samples, judge, speedOf } from '@/device/stability/stability';
import { allowed } from '@/device/sync/allowed';
import { Pace, waitAfter } from '@/device/sync/pace';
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
        const pace = new Pace(() => speed);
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

    it('halves the chunk after each one that is lost', () => {
        const pace = new Pace(() => 100_000);
        for (const next of [2 << 20, 1 << 20, 512 << 10, 256 << 10, 128 << 10, 64 << 10, 64 << 10]) {
            pace.failed(pace.chunk, new DeviceError('no_connection'));
            expect(pace.chunk).toBe(next);
        }
        pace.passed(1000);
        expect(pace.chunk).toBe(64 << 10);
        pace.passed(pace.chunk);
        expect(pace.chunk).toBe(4 << 20);
    });

    it('sends nothing larger again than something on the way lets pass, whatever else gets through', () => {
        const pace = new Pace(() => 100_000);
        const refused = (status: number) => new DeviceError('server_error', { status });
        expect(pace.failed(pace.chunk, refused(413))).toBe(true);
        expect(pace.failed(pace.chunk, refused(413))).toBe(true);
        pace.passed(pace.chunk);
        expect(pace.chunk).toBe(1 << 20);
        for (let i = 0; i < 4; i++) expect(pace.failed(pace.chunk, refused(413))).toBe(true);
        expect(pace.chunk).toBe(64 << 10);
        expect(pace.failed(pace.chunk, refused(413))).toBe(false);
        expect(pace.failed(pace.chunk, refused(500))).toBe(false);
    });

    it.each([408, 504])(
        'halves the chunk also when something on the way loses patience with %i',
        (status) => {
            const pace = new Pace(() => 100_000);
            pace.failed(pace.chunk, new DeviceError(status === 408 ? 'busy' : 'server_error', { status }));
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
