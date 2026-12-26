// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useAutosave } from '@/fill/device';

// Outside a component Vue warns that it cannot clean up; there is nothing to clean up here.
beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(console, 'warn').mockImplementation(() => {});
});
afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
});

describe('saving by itself', () => {
    it('saves once after several changes', async () => {
        const write = vi.fn();
        const save = useAutosave(write);
        save.soon();
        await vi.advanceTimersByTimeAsync(200);
        save.soon();
        await vi.advanceTimersByTimeAsync(200);
        expect(write).not.toHaveBeenCalled();
        await vi.advanceTimersByTimeAsync(200);
        expect(write).toHaveBeenCalledTimes(1);
        expect(save.savedAt.value).toBe(Date.now() - 100);
    });

    it('never has two saves on the way, and the later one is last', async () => {
        const order: string[] = [];
        let n = 0;
        const save = useAutosave(async () => {
            const own = ++n;
            order.push(`begin ${own}`);
            await new Promise((r) => setTimeout(r, own === 1 ? 500 : 10));
            order.push(`end ${own}`);
        });
        void save.now();
        const second = save.now();
        await vi.advanceTimersByTimeAsync(1000);
        await second;
        expect(order).toEqual(['begin 1', 'end 1', 'begin 2', 'end 2']);
    });

    it('keeps what went wrong until a save works, and never says "saved" for it', async () => {
        const full = new Error('no room');
        const write = vi.fn().mockRejectedValueOnce(full);
        const save = useAutosave(write);
        expect(await save.now()).toBe(false);
        expect(save.failed.value).toBe(full);
        expect(save.savedAt.value).toBeNull();
        expect(await save.now()).toBe(true);
        expect(save.failed.value).toBeNull();
        expect(save.savedAt.value).not.toBeNull();
    });
});
