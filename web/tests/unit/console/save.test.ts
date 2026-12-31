// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { nameIn } from '@/console/save';

test('a file keeps the name that the server gives it, in each way of writing it', () => {
    expect(nameIn('attachment; filename=list.csv')).toBe('list.csv');
    expect(nameIn('attachment; filename="Village health day.xlsx"')).toBe('Village health day.xlsx');
    expect(nameIn('attachment; filename="The \\"new\\" well.xlsx"')).toBe('The "new" well.xlsx');
    expect(nameIn("attachment; filename*=UTF-8''two%20words.csv")).toBe('two words.csv');
    expect(nameIn("attachment; filename*=utf-8''%E0%A6%97%E0%A7%8D%E0%A6%B0%E0%A6%BE%E0%A6%AE.csv")).toBe(
        'গ্রাম.csv',
    );
    expect(nameIn('')).toBe('obhijatra');
});
