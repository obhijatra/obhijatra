// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RepeatInstance } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import { confirm } from '@/ui/dialogs';
import { showSnack } from '@/ui/snackbar';
import type { Fill } from '../context';
import { entryTitle, questionsIn } from '../tree';
import { t } from '../wording';

/**
 * Takes an entry out. Asks first when it holds answers, and offers to put it back for a while afterwards. True
 * when it is gone.
 */
export async function removeEntry(fill: Fill, entry: RepeatInstance): Promise<boolean> {
    // What was typed a moment ago counts as an answer, and must come back with the others.
    await fill.flush();
    const title = entryTitle(entry);
    const answers = questionsIn(entry).filter((q) => q.answered).length;
    const sure =
        answers === 0 ||
        (await confirm({
            title: t('entry_delete_ask', { title }),
            text: t('entry_delete_text', { n: answers }),
            confirm: t('entry_remove'),
            danger: true,
        }));
    if (!sure) return false;
    const undo = entry.parent.remove(entry);
    fill.changed();
    showSnack(t('entry_removed', { title }), {
        label: common('undo'),
        run: () => {
            undo();
            fill.changed();
        },
    });
    return true;
}
