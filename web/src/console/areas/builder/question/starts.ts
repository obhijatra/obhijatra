// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import type { Option } from '@/ui/options';
import type { Item } from '../model/outline';
import { choiceOptions } from '../ruleWords';

/**
 * Whether the converter works a start value out instead of taking it as it is written: "today()", "${age} + 1". It goes
 * by the signs of a formula alone, so "+880" and "a - b" are worked out too.
 */
export const isWorkedOut = (text: string): boolean =>
    /\$\{|[\p{L}_][\p{L}\p{N}_.:-]*\(|[*+|]|(?:^|\s)-\s|\s(?:mod|div)\s/u.test(text);

/** The moment of filling in, as each type of date writes it. */
export const NOW: Readonly<Record<string, string>> = {
    date: 'today()',
    time: 'now()',
    dateTime: 'now()',
};

/** The choices with which a question can begin; null when they stand elsewhere or it has none. */
export const startOptions = (
    book: Workbook,
    item: Item,
    language: string | null,
): readonly Option[] | null =>
    item.type === 'select_one' || item.type === 'select_multiple'
        ? choiceOptions(book, item, language)
        : null;
