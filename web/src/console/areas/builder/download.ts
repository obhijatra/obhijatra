// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref } from 'vue';
import { showSnack } from '@/ui/snackbar';
import { saveAs } from '../../save';
import { problemText } from '../forms/problems';
import { useEditor } from './editor';
import { settingOf } from './model/settings';
import { useSession } from './session';

/** The form on screen as a file for Excel, named like the form. */
export function useDownload() {
    const editor = useEditor();
    const session = useSession();
    const downloading = ref(false);
    async function download(): Promise<void> {
        downloading.value = true;
        try {
            const { book } = editor;
            const name = settingOf(book, 'form_id') || settingOf(book, 'form_title') || 'form';
            saveAs(await session.spreadsheet(), `${name.replace(/[\\/:*?"<>|]/g, '_')}.xlsx`);
        } catch (e) {
            showSnack(problemText(e));
        }
        downloading.value = false;
    }
    return { download, downloading };
}
