// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RecordSummary } from '@/device';
import { confirm } from '@/ui/dialogs';
import { showSnack } from '@/ui/snackbar';
import { t } from '../words';
import { vault } from './app';

/**
 * Asks, and then deletes the copies of those of these records that the server has. A record and its corrections
 * go together, also where only one of them was given. True if it was done.
 */
export async function deleteCopies(records: readonly RecordSummary[]): Promise<boolean> {
    const wanted = new Set(records.filter((r) => r.mayForget).map((r) => r.group));
    const ids = (await vault().records.list('sent')).filter((r) => wanted.has(r.group)).map((r) => r.id);
    const n = ids.length;
    const stay = records.filter((r) => r.state === 'sent' && !r.mayForget).length;
    const text = [
        t('copy_delete_text', { n: wanted.size }),
        ...(n > wanted.size ? [t('copy_delete_corrected')] : []),
        ...(stay > 0 ? [t('copy_delete_stay', { n: stay })] : []),
    ].join(' ');
    const done = await confirm({
        title: t('copy_delete_ask', { n }),
        text,
        confirm: t('copy_delete_yes', { n }),
        danger: true,
        work: () => vault().records.forget(ids),
    });
    if (done) showSnack(t('copy_deleted', { n }));
    return done;
}
