// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { send } from '@/lib/api/client';

/** The name that the server gives a file: attachment; filename*=UTF-8''list.csv */
function nameOf(res: Response): string {
    const found = /filename\*=UTF-8''([^;]+)/.exec(res.headers.get('Content-Disposition') ?? '');
    return found ? decodeURIComponent(found[1]!) : 'obhijatra';
}

/**
 * Fetches a file and puts it into the person's downloads. Going through fetch, and not through a link,
 * lets the page say what went wrong instead of showing an answer meant for programs.
 */
export async function download(url: string): Promise<void> {
    const res = await send('GET', url);
    const link = document.createElement('a');
    link.href = URL.createObjectURL(await res.blob());
    link.download = nameOf(res);
    link.click();
    // Browsers read the file after the click has been dealt with.
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}
