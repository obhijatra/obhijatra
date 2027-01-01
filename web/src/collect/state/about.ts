// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LocationQuery } from 'vue-router';

// What a record is about, as an address says it. Apart from entry.ts, which reads forms: the start of the app needs only
// this.

/** An entry with which a record begins: the IDs of its list and of its row. */
export interface About {
    list: string;
    row: string;
}

/** How an address says it. */
export const aboutQuery = ({ list, row }: About): string => `?${new URLSearchParams({ list, row })}`;

export function readAbout({ list, row }: LocationQuery): About | undefined {
    return typeof list === 'string' && typeof row === 'string' ? { list, row } : undefined;
}
