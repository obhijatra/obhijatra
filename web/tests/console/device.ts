// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Env } from '../../src/device/env';
import { enrol } from '../../src/device/sync/enrol';
import { readLink } from '../../src/device/sync/link';
import type { Database } from '../../src/device/vault/database';
import type { RegistrySchema } from '../../src/device/vault/schema';

const env = {
    now: Date.now,
    elapsed: () => performance.now(),
    sleep: (ms: number) => new Promise<void>((r) => void setTimeout(r, ms).unref()),
    random: Math.random,
    fetch: (url: string, init: RequestInit) => fetch(url, init),
} as unknown as Env;

/** A phone that forgets everything at once: these tests need only what the server learns. */
const nothingKept = {
    write: (_: string[], work: (tx: unknown) => unknown) =>
        Promise.resolve(work({ objectStore: () => ({ getAll: () => [], add() {}, put() {}, delete() {} }) })),
} as unknown as Database<RegistrySchema>;

/** Connects a device with the link of its code, as the collecting page does (contracts/osp-v1.md, 3). */
export async function connect(link: string, model: string): Promise<void> {
    await enrol(env, nothingKept, readLink(link), { os: 'Android 14', app: '0.1.0', model });
}
