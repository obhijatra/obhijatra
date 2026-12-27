// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';

/**
 * How links move between pages without loading the site again. The components do not depend on a
 * router; a part of the website that has one provides it once:
 *
 *     app.provide(linkHost, {
 *         href: (to) => router.resolve(to).href,
 *         go: (to) => void router.push(to),
 *     });
 */
export interface LinkHost {
    href(to: string): string;
    go(to: string): void;
}

export const linkHost: InjectionKey<LinkHost> = Symbol('linkHost');

const plain: LinkHost = {
    href: (to) => to,
    go: (to) => location.assign(to),
};

export function useLinkHost(): LinkHost {
    return inject(linkHost, plain);
}

/** False for clicks the browser should handle itself: new tab, new window, download. */
export function isPlainClick(e: MouseEvent): boolean {
    return e.button === 0 && !e.defaultPrevented && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
}
