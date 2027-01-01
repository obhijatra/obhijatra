// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive } from 'vue';
import { errorText } from '@/lib/i18n';
import { fetchAndSave } from '../../save';

/** The tables that a session can be saved as. "all" is one workbook with all of them. */
export type Table = 'all' | 'polls' | 'answers' | 'entries' | 'quiz' | 'people';

/** Saves files on this computer, one after the other. */
function useFiles<What extends string>(address: (what: What) => string) {
    const state = reactive({
        /** Which one is on its way. */
        busy: '',
        failure: '',
        async save(what: What) {
            if (state.busy) return;
            state.busy = what;
            state.failure = '';
            try {
                await fetchAndSave(address(what));
            } catch (e) {
                state.failure = errorText(e);
            } finally {
                state.busy = '';
            }
        },
    });
    return state;
}

/** The tables of a session: all in one workbook, or one as CSV. */
export const useExports = (session: string) =>
    useFiles<Table>(
        (table) => `/api/v1/live/${session}/export/${table}?format=${table === 'all' ? 'xlsx' : 'csv'}`,
    );

/** The figures of all sessions of a project, or of all projects in which this person may see them. */
export const useFigures = (project: string) =>
    useFiles<'here' | 'all'>(
        (which) => `/api/v1/live/figures?format=xlsx${which === 'here' ? `&project=${project}` : ''}`,
    );
