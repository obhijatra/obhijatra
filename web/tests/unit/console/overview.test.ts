// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { beforeAll, expect, test } from 'vitest';
import { diskWarning } from '@/console/areas/overview/disk';
import { t } from '@/console/words';
import type { WaitingOut } from '@/lib/api/types.gen';

beforeAll(() => t.load());

const item = (kind: string, count: number): WaitingOut => ({ kind, count, project: '', id: '', name: '' });

test('Whoever looks after the server is told that its disk is getting full, and what that means', () => {
    expect(diskWarning([])).toBeUndefined();
    expect(diskWarning([item('devices', 3)])).toBeUndefined();
    const low = diskWarning([item('devices', 3), item('disk_low', 3_100_000_000)]);
    expect(low?.tone).toBe('warning');
    expect(low?.text).toContain('3.1 GB are free');
    const full = diskWarning([item('disk_full', 1_200_000_000)]);
    expect(full?.tone).toBe('error');
    expect(full?.text).toContain('Only 1.2 GB are free');
    expect(full?.text).toContain('wait safely on the phones');
});
