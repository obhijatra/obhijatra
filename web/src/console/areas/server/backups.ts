// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, watch } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { BackupsOut } from '@/lib/api/types.gen';
import { showSnack } from '@/ui/snackbar';
import { type Async, useAsync } from '@/ui/use/async';
import { s } from './words';

/** The backups of the server. While one is being made, the page looks every moment how far it is. */
export function useBackups(): Async<BackupsOut> {
    let looking = false;
    const of = useAsync((signal) => call('GET /api/v1/backups', { signal, background: looking }));
    let timer: ReturnType<typeof setTimeout> | undefined;
    /** Only these looks are the page's own. What a person asks for keeps them signed in, or lets them sign in. */
    const look = () => {
        looking = true;
        void of.run(); // reads looking before it comes back
        looking = false;
    };
    watch([() => of.data, () => of.error], ([now, error], [before]) => {
        clearTimeout(timer);
        if (error instanceof ApiError && error.status === 401) return;
        if (now?.doing) timer = setTimeout(look, error ? 5_000 : 1_500);
        else if (now && !error) {
            if (before?.doing) ended(before, now);
            // One is due, and the server begins it within a minute.
            if (now.next && now.next <= now.clock.now) timer = setTimeout(look, 10_000);
        }
    });
    onScopeDispose(() => clearTimeout(timer));
    return of;
}

/** Says how a backup ended. Why one failed stands on the page. */
export function ended(before: BackupsOut, now: BackupsOut): void {
    if (now.failed) return;
    const good = now.good;
    // The server notes the new one a moment before it stops being busy, so the look before this one can know it already.
    // One of a day when the clock was ahead is not it.
    const noted = (since: number) => !!good && since <= good.at && good.at <= now.clock.now;
    const made = good && (good.at !== before.good?.at || (!!before.doing && noted(before.doing.since)));
    // Otherwise the server was switched off meanwhile, and does not know yet that it broke off.
    showSnack(s(made ? 'make_done' : 'make_broken'));
}

/**
 * A time as the clock of the server shows it, for formatDateTime, which knows only the clock of this computer.
 * `zone` is as the server writes it, such as +06:00.
 */
export function onServerClock(when: number, zone: string): number {
    return when + (minutes(zone) + new Date(when).getTimezoneOffset()) * 60_000;
}
/** How far the clock of this computer is ahead of Greenwich at a time, written as the server writes it. */
export function zoneHere(when: number): string {
    const ahead = -new Date(when).getTimezoneOffset();
    const two = (n: number) => String(Math.trunc(n)).padStart(2, '0');
    return `${ahead < 0 ? '-' : '+'}${two(Math.abs(ahead) / 60)}:${two(Math.abs(ahead) % 60)}`;
}
function minutes(zone: string): number {
    const [, sign, h, m] = /^([+-])(\d\d):(\d\d)$/.exec(zone) ?? [];
    return (sign === '-' ? -1 : 1) * (Number(h ?? 0) * 60 + Number(m ?? 0));
}

/** Why the last one failed, as the server names it. */
export const REASONS = ['room', 'away', 'folder', 'large', 'check', 'stopped'] as const;

export function reason(failed: string): string {
    const known = REASONS.find((r) => r === failed);
    return s(known ? `failed_${known}` : 'failed_other');
}

/** Where a backup is on the server, in the way in which its system writes it. */
export const pathOf = (folder: string, name: string): string =>
    `${folder}${folder.includes('\\') ? '\\' : '/'}${name}`;
