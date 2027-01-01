// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { t } from '../words';

/** What was looked for in a list, and what was found: one more than "most" if there are more. */
export interface Search {
    search: string;
    most: number;
    /** All entries of the list. */
    size: number;
    found: readonly unknown[];
}

/** How many entries are shown, and how to find the others. */
export function foundNote({ search, most, size, found }: Search): string {
    if (size === 0) return t('list_none');
    if (found.length <= most) return t('list_found', { n: found.length });
    return search.trim() ? t('list_first_found', { n: most }) : t('list_first', { n: most, all: size });
}
