// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../../../strings/hosting.en.json';
import { strings } from '@/lib/i18n';
import { w } from '@/polls/words';

/** What hosts read. Where they see the same as participants, it is said in the words of those pages. */
export const h = strings<typeof en>('hosting');

export const liveWords = {
    load: async () => {
        await Promise.all([h.load(), w.load()]);
    },
};
