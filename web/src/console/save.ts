// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { send } from '@/lib/api/client';
import { errorText } from '@/lib/i18n';
import { showSnack } from '@/ui/snackbar';
import { isPlainClick } from '@/ui/use/link';

function follow(href: string, name: string): void {
    const link = document.createElement('a');
    link.href = href;
    link.download = name;
    document.body.append(link);
    link.click();
    link.remove();
}

/**
 * Has the browser save a file from the server, under the name that the server gives it. It asks first whether
 * there is one for this person, so that what stands in the way is said by the page, and not by the browser or
 * in a file. Throws an ApiError, like every request.
 */
export async function saveFrom(url: string): Promise<void> {
    await send('HEAD', url);
    follow(url, '');
}

/** For a click on a link to such a file. What stands in the way is said at the edge of the page. */
export function saveLinked(e: MouseEvent): void {
    if (!isPlainClick(e)) return;
    e.preventDefault();
    saveFrom((e.currentTarget as HTMLAnchorElement).href).catch((x) => showSnack(errorText(x)));
}

/** The name in a Content-Disposition: filename*=utf-8''%E0%A6%97.csv, filename="Two words.csv" or filename=list.csv */
export function nameIn(header: string): string {
    const whole = /filename\*=utf-8''([^;]+)/i.exec(header);
    if (whole) return decodeURIComponent(whole[1]!);
    const [, quoted, plain] = /filename=(?:"((?:[^"\\]|\\.)*)"|([^;]+))/i.exec(header) ?? [];
    return quoted?.replace(/\\(.)/g, '$1') ?? plain?.trim() ?? 'obhijatra';
}

/**
 * The same for a file that the server makes on request: it is fetched first, so that the page can say
 * what went wrong. Not for files of any size, because the whole of it has to fit into memory.
 */
export async function fetchAndSave(url: string): Promise<void> {
    const res = await send('GET', url);
    saveAs(await res.blob(), nameIn(res.headers.get('Content-Disposition') ?? ''));
}

/** A name for a file, without the marks that Windows, Android and others do not allow in one. */
export const fileName = (name: string, ending: string): string =>
    `${name
        .replace(/[\\/:*?"<>|\p{Cc}\s]+/gu, ' ')
        .trim()
        .slice(0, 100)}.${ending}`;

/** Has the browser save something that exists only on this page. */
export function saveAs(content: Blob, name: string): void {
    const url = URL.createObjectURL(content);
    follow(url, name);
    // Some browsers read the content only after the click has been dealt with.
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
