// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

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

/** Has the browser save something that exists only on this page. */
export function saveAs(content: Blob, name: string): void {
    const url = URL.createObjectURL(content);
    follow(url, name);
    // Some browsers read the content only after the click has been dealt with.
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
