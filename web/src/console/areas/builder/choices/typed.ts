// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, type ComputedRef, ref } from 'vue';
import { textOf } from '../model/sheets';

/**
 * What a field shows while somebody types in it. The workbook gives a text without the spaces at its ends, so
 * without this the space between two words would go as soon as it is typed.
 */
export function useTyped(given: () => string): {
    shown: ComputedRef<string>;
    typed: (text: string) => string;
    left: () => void;
} {
    const own = ref<string | null>(null);
    return {
        shown: computed(() => (own.value !== null && textOf(own.value) === given() ? own.value : given())),
        /** Keeps what stands in the field now and gives what the workbook gets. */
        typed: (text) => textOf((own.value = text)),
        left: () => (own.value = null),
    };
}
