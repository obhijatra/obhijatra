// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import { showSnack } from '@/ui/snackbar';
import { undo } from '../../undo';
import { d } from './words';

/** The server takes this many records at once. */
const MOST = 1000;

type What = 'delete' | 'restore' | 'purge';

/** Moves records into the bin, out of it, or deletes them for good. Gives how many it changed. */
export async function changeAll(what: What, form: string, ids: readonly string[]): Promise<number> {
    let changed = 0;
    for (let i = 0; i < ids.length; i += MOST) {
        const answer = await call(`POST /api/v1/forms/{form}/submissions/${what}`, {
            path: { form },
            body: { ids: ids.slice(i, i + MOST) },
        });
        changed += answer.changed;
    }
    return changed;
}

/** Brings records back that were just put into the bin, or tells that they are still there. */
export async function bringBack(form: string, ids: readonly string[]): Promise<boolean> {
    const n = ids.length;
    const back = await undo(d('restore_failed', { n }), () => changeAll('restore', form, ids));
    if (back) showSnack(d('restored', { n }));
    return back;
}
