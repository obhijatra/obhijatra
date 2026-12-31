// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { Attempt } from '@/lib/api/attempt';
import { common, errorText } from '@/lib/i18n';
import { confirm } from '@/ui/dialogs';

/**
 * Does what the button of a short message promises. The page that offered it may be gone by then, so a
 * failure is told in a dialog, which stays until it has worked or the person gives up. `failed` says
 * what has not happened. True when it has worked.
 */
export async function undo(failed: string, work: (attempt: Attempt) => Promise<unknown>): Promise<boolean> {
    const attempt = new Attempt();
    try {
        await work(attempt);
        return true;
    } catch (e) {
        return confirm({
            title: failed,
            text: errorText(e),
            confirm: common('try_again'),
            work: () => work(attempt),
        });
    }
}
