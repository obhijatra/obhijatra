// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef } from 'vue';

/**
 * Files on their way from one page to another: somebody adds a form that the project has already, and
 * goes on to that form with the same files.
 */
export const carried = shallowRef<{ form: string; files: File[] } | null>(null);

export function takeCarried(form: string): File[] | null {
    const { value } = carried;
    carried.value = null;
    return value?.form === form ? value.files : null;
}

/** What people have typed about the next version of a form and not saved yet, by the form's ID. */
export const typed = new Map<string, string>();
