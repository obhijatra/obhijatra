// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive } from 'vue';
import { errorText } from '@/lib/i18n';
import { fetchAndSave } from '../../save';

/** The tables that a session can be saved as. "all" is one workbook with all of them. */
export type Table = 'all' | 'polls' | 'answers' | 'entries' | 'quiz' | 'people';

/** Saves tables of a session on this computer, one after the other. */
export function useExports(session: string) {
    const state = reactive({
        /** Which one is on its way. */
        busy: '' as Table | '',
        failure: '',
        async save(table: Table, format: 'xlsx' | 'csv') {
            if (state.busy) return;
            state.busy = table;
            state.failure = '';
            try {
                await fetchAndSave(`/api/v1/live/${session}/export/${table}?format=${format}`);
            } catch (e) {
                state.failure = errorText(e);
            } finally {
                state.busy = '';
            }
        },
    });
    return state;
}
