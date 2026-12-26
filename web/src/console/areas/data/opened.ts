// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive, watch } from 'vue';
import { me } from '../../session';
import type { OpenedForm } from './opened/form';

/**
 * The end-to-end encrypted forms whose key file has been opened in this browser, by form. They last
 * while the page is open, through all its parts; a reload forgets them.
 */
export const opened = shallowReactive(new Map<string, OpenedForm>());

export function forget(form: string): void {
    opened.get(form)?.close();
    opened.delete(form);
}

// The next person at this computer has to bring a key of their own.
watch(
    () => me.value?.id,
    () => [...opened.keys()].forEach(forget),
);
