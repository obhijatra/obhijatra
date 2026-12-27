// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, it, vi } from 'vitest';
import { browserEnv } from '@/device/env';

afterEach(() => vi.unstubAllGlobals());

it('hears of another network, and not of each new guess at the speed of the same one', () => {
    const page = new EventTarget();
    const connection = Object.assign(new EventTarget(), { type: 'wifi', downlink: 10 });
    vi.stubGlobal('window', page);
    vi.stubGlobal('navigator', { onLine: true, connection });
    let changes = 0;
    const undo = browserEnv().onNetworkChange(() => changes++);
    const change = (now: Partial<typeof connection>) => {
        Object.assign(connection, now);
        connection.dispatchEvent(new Event('change'));
        return changes;
    };
    expect(change({ downlink: 1.4 })).toBe(0);
    expect(change({ type: 'cellular' })).toBe(1);
    expect(change({ downlink: 0.3 })).toBe(1);
    expect(change({ type: 'wifi', downlink: 10 })).toBe(2);
    // From one Wi-Fi to another there is a moment without any.
    page.dispatchEvent(new Event('offline'));
    page.dispatchEvent(new Event('online'));
    expect(changes).toBe(4);
    undo();
    page.dispatchEvent(new Event('online'));
    expect(change({ type: 'cellular' })).toBe(4);
});
