// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { BackupsOut } from '@/lib/api/types.gen';
import { showSnack } from '@/ui/snackbar';
import { type Async, useAsync } from '@/ui/use/async';
import { s } from './words';

/** The backups of the server. While one is being made, the page looks every moment how far it is. */
export function useBackups(): Async<BackupsOut> {
    let looking = false;
    const of = useAsync((signal) => call('GET /api/v1/backups', { signal, background: looking }));
    let timer: ReturnType<typeof setTimeout> | undefined;
    watch([() => of.data, () => of.error], ([now, error], [before]) => {
        clearTimeout(timer);
        looking = !!now?.doing;
        if (looking) timer = setTimeout(() => void of.run(), error ? 5_000 : 1_500);
        else if (before?.doing && now && !now.failed) showSnack(s('make_done'));
    });
    onScopeDispose(() => clearTimeout(timer));
    return of;
}

/** Why the last one failed, as the server names it. */
export const REASONS = ['room', 'folder', 'check'] as const;

export function reason(failed: string): string {
    const known = REASONS.find((r) => r === failed);
    return s(known ? `failed_${known}` : 'failed_other');
}

/** Where a backup is on the server, in the way in which its system writes it. */
export const pathOf = (folder: string, name: string): string =>
    `${folder}${folder.includes('\\') ? '\\' : '/'}${name}`;
