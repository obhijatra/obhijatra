// @vitest-environment happy-dom
// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { beforeEach, expect, it, vi } from 'vitest';

// Who uses this device, as the pages see it. The stores themselves are for tests/unit/device.

const store = vi.hoisted(() => ({
    people: [] as { id: string; joined: boolean }[],
    remove: (() => Promise.resolve()) as (id: string) => Promise<void>,
}));
vi.mock('@/collect/state/start', () => ({ obstacle: () => Promise.resolve(null) }));
vi.mock('@/device', async (original) => ({
    ...(await original<typeof import('@/device')>()),
    Device: class {
        subscribe = () => () => {};
        start = () => Promise.resolve();
        unfinished = () => Promise.resolve([]);
        people = () => Promise.resolve([...store.people]);
        remove = (id: string) => store.remove(id);
        engine = (person: string) =>
            Promise.resolve({
                subscribe: () => () => {},
                vault: { person, unlocked: true, unlock: () => Promise.resolve(), subscribe: () => () => {} },
            });
    },
}));

beforeEach(async () => {
    vi.resetModules();
    localStorage.clear();
    store.people = [
        { id: 'karim', joined: true },
        { id: 'rina', joined: true },
    ];
    store.remove = (id) => {
        store.people = store.people.filter((p) => p.id !== id);
        return Promise.resolve();
    };
});

it('knows who worked last also after they could not be taken off', async () => {
    const { choose, remove, start, unlock } = await import('@/collect/state/app');
    await start();
    await choose('rina');
    await unlock('580264');
    store.remove = () => Promise.reject(new Error('unsent_records'));
    await expect(remove('rina')).rejects.toThrow('unsent_records');

    // Opened again, it is hers; and when the office empties her store, she learns why it is gone.
    vi.resetModules();
    const again = await import('@/collect/state/app');
    await again.start();
    expect(again.personId.value).toBe('rina');
    store.people = store.people.filter((p) => p.id !== 'rina');
    await again.readPeople();
    expect(again.emptied.value).toBe(true);
});

it('does not speak of the office when she was taken off and only her store could not be deleted', async () => {
    const { choose, remove, start, unlock } = await import('@/collect/state/app');
    await start();
    await choose('rina');
    await unlock('580264');
    store.remove = (id) => {
        store.people = store.people.filter((p) => p.id !== id);
        return Promise.reject(new Error('storage_unavailable'));
    };
    await expect(remove('rina')).rejects.toThrow('storage_unavailable');
    vi.resetModules();
    const again = await import('@/collect/state/app');
    await again.start();
    expect(again.emptied.value).toBe(false);
});

it('does not speak of the office when she has left by herself', async () => {
    const { choose, emptied, remove, start, unlock } = await import('@/collect/state/app');
    await start();
    await choose('rina');
    await unlock('580264');
    await remove('rina');
    expect(emptied.value).toBe(false);
});
