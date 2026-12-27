// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import * as device from '@/device';
import { browserEnv } from '@/device/env';
import { placesFrom } from '../shared/place';
import '../shared/crypto';
import '../shared/entities';
import '../shared/messages';
import '../shared/vault';
import { type Report, runAll } from './vitest';

placesFrom(async () => {
    // It stands still otherwise, so that waits can be compared to the millisecond.
    let now = Date.now();
    return {
        tab: () => ({ ...browserEnv(), now: () => now }),
        forward: (ms) => {
            now += ms;
        },
    };
});

declare global {
    interface Window {
        runTests: () => Promise<Report>;
        device: typeof device;
        timings?: Record<string, number>;
    }
}

window.runTests = runAll;
window.device = device;
