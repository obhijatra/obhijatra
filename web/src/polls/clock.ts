// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, ref, type Ref } from 'vue';

/** The server's time, looked at a few times a second while `running` says that somebody is waiting for it. */
export function useClock(now: () => number, running: () => boolean): Readonly<Ref<number>> {
    const time = ref(now());
    const timer = setInterval(() => {
        if (running()) time.value = now();
    }, 200);
    onScopeDispose(() => clearInterval(timer));
    return time;
}

/** Whole seconds until a moment; the last one counts until it is over. */
export const secondsUntil = (then: number, now: number): number =>
    Math.max(0, Math.ceil((then - now) / 1000));
