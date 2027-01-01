// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../../../strings/programs.en.json';
import { strings } from '@/lib/i18n';
import { p } from '../people/words';

/** For what lets other apps and programs in, or tells them something. */
export const o = strings<typeof en>('programs');

/** What a right is called is said in the words of the roles. */
export const keyWords = {
    load: async () => {
        await Promise.all([o.load(), p.load()]);
    },
};
