// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { beforeAll, expect, test } from 'vitest';
import { serverWarnings } from '@/console/areas/overview/server';
import { t } from '@/console/words';
import type { WaitingOut } from '@/lib/api/types.gen';

beforeAll(() => t.load());

const item = (kind: string, count: number): WaitingOut => ({ kind, count, project: '', id: '', name: '' });

test('Whoever looks after the server is told that its disk is getting full, and what that means', () => {
    expect(serverWarnings([])).toEqual([]);
    expect(serverWarnings([item('devices', 3)])).toEqual([]);
    const [low] = serverWarnings([item('devices', 3), item('disk_low', 3_100_000_000)]);
    expect(low?.tone).toBe('warning');
    expect(low?.text).toContain('3.1 GB are free');
    const [full] = serverWarnings([item('disk_full', 1_200_000_000)]);
    expect(full?.tone).toBe('error');
    expect(full?.text).toContain('Only 1.2 GB are free');
    expect(full?.text).toContain('wait safely on the phones');
});

test('A certificate that ends soon says when, and leads to the page that explains it', () => {
    const [w] = serverWarnings([item('certificate', Date.UTC(2027, 0, 14, 6))]);
    expect(w).toMatchObject({ tone: 'error', to: '/server' });
    expect(w!.text).toContain('It ends on 14 January 2027.');
});

test('Whoever looks after the backups is told what is wrong with them, and where to put it right', () => {
    const now = Date.now();
    const all = serverWarnings([
        item('disk_low', 3_100_000_000),
        item('backup_none', 0),
        item('backup_old', now - 9 * 86_400_000),
        item('backup_failed', now - 3 * 86_400_000),
        item('backup_failed', 0),
        item('backup_missing', now - 3_600_000),
    ]);
    expect(all.map((w) => w.to)).toEqual([undefined, ...Array(5).fill('/server/backups')]);
    expect(all.map((w) => w.tone)).toEqual(['warning', 'warning', 'warning', 'error', 'error', 'error']);
    expect(all[3]!.text).toContain('3 days ago');
    expect(all[4]!.text).toContain('never been a good one');
    expect(all[5]!.heading).toBe('Some files are missing on this server');
});
