// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { send } from '@/lib/api/client';

function follow(href: string, name: string): void {
    const link = document.createElement('a');
    link.href = href;
    link.download = name;
    document.body.append(link);
    link.click();
    link.remove();
}

/** Has the browser save a file from the server, under the name that the server gives it. */
export const saveFrom = (url: string): void => follow(url, '');

/** The name that the server gives a file: attachment; filename*=UTF-8''list.csv */
function nameOf(res: Response): string {
    const found = /filename\*=UTF-8''([^;]+)/.exec(res.headers.get('Content-Disposition') ?? '');
    return found ? decodeURIComponent(found[1]!) : 'obhijatra';
}

/**
 * The same for a file that the server makes on request: it is fetched first, so that the page can say
 * what went wrong. Not for files of any size, because the whole of it has to fit into memory.
 */
export async function fetchAndSave(url: string): Promise<void> {
    const res = await send('GET', url);
    saveAs(await res.blob(), nameOf(res));
}

/** Has the browser save something that exists only on this page. */
export function saveAs(content: Blob, name: string): void {
    const url = URL.createObjectURL(content);
    follow(url, name);
    // Some browsers read the content only after the click has been dealt with.
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
