// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, watch } from 'vue';
import type { Refusal } from './server';

/** Does the same again after a while and as soon as a connection is back, for as long as `why` may pass by itself. */
export function useAnotherTry(why: () => Refusal | null, again: () => void): void {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let tries = 0;
    const online = () => why()?.passes && again();
    watch(why, (e) => {
        clearTimeout(timer);
        if (!e) return;
        if (!e.passes && !(e.more.opens_at && e.wait)) return;
        // At most every ten seconds at first, then every few minutes; a link that opens tomorrow waits here in vain.
        const wait = Math.max(e.wait, Math.min(10_000 * 2 ** tries++, 300_000)) * (1 + 0.2 * Math.random());
        if (wait < 2 ** 31) timer = setTimeout(again, wait);
    });
    addEventListener('online', online);
    onBeforeUnmount(() => {
        clearTimeout(timer);
        removeEventListener('online', online);
    });
}
