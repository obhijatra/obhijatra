// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { isYes } from '../model/outline';

/** What a cell such as "required" says: never, always, or worked out by a condition. */
export type Need = 'no' | 'yes' | 'rule';

const NO = /^(?:no|false|false\(\))$/i;

export const needOf = (text: string): Need => (!text || NO.test(text) ? 'no' : isYes(text) ? 'yes' : 'rule');
