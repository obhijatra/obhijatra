// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import { showSnack } from '@/ui/snackbar';
import { undo } from '../../undo';
import { d } from './words';

/** The server takes this many records at once. */
const MOST = 1000;

type What = 'delete' | 'restore' | 'purge';

/**
 * Does something to many records. What this gives can be called once more after a failure: it goes on where
 * it had stopped, and tells in the end how many records were changed in all.
 */
export function inPortions(
    ids: readonly string[],
    work: (some: string[], attempt: Attempt) => Promise<{ changed: number }>,
): () => Promise<number> {
    const attempt = new Attempt();
    let left = [...ids];
    let changed = 0;
    return async () => {
        while (left.length) {
            changed += (await work(left.slice(0, MOST), attempt)).changed;
            left = left.slice(MOST);
        }
        return changed;
    };
}

/** Moves records into the bin, out of it, or deletes them for good; see inPortions. */
export const changeAll = (what: What, form: string, ids: readonly string[]): (() => Promise<number>) =>
    inPortions(ids, (some, attempt) =>
        call(`POST /api/v1/forms/{form}/submissions/${what}`, {
            path: { form },
            body: { ids: some },
            attempt,
        }),
    );

/** Brings records back that were just put into the bin, or tells that they are still there. */
export async function bringBack(form: string, ids: readonly string[]): Promise<boolean> {
    const n = ids.length;
    const back = await undo(d('restore_failed', { n }), changeAll('restore', form, ids));
    if (back) showSnack(d('restored', { n }));
    return back;
}
