// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Template, templateURL } from '@/converter';
import type { f } from './words';

// The spreadsheets that come with the converter (converter/python/templates.py).

export interface Example {
    file: Template;
    name: Parameters<typeof f>[0];
    about: Parameters<typeof f>[0];
}

export const EXAMPLES: Example[] = [
    { file: 'household-visit.xlsx', name: 'example_household', about: 'example_household_text' },
    { file: 'question-types.xlsx', name: 'example_types', about: 'example_types_text' },
    { file: 'blank-form.en.xlsx', name: 'example_blank_en', about: 'example_blank_en_text' },
    { file: 'blank-form.bn.xlsx', name: 'example_blank_bn', about: 'example_blank_bn_text' },
];

/** An example as if the person had chosen it from their own files. */
export async function exampleFile(name: string): Promise<File | null> {
    const example = EXAMPLES.find((x) => x.file === name);
    const url = example && templateURL(example.file);
    if (!url) return null;
    const res = await fetch(url);
    return res.ok ? new File([await res.blob()], example.file) : null;
}
