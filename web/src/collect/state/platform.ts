// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, shallowRef } from 'vue';
import { isPrivate } from './start';

// How the app gets onto the Home Screen differs from phone to phone, and on an iPhone it matters: only
// from there does the phone keep what is stored for more than seven days.

export type Platform = 'ios' | 'android' | 'computer';

export function platformOf(agent: string, touchPoints: number): Platform {
    // An iPad says that it is a Mac, but a Mac has no touch screen.
    if (/iPhone|iPad|iPod/.test(agent) || (/Macintosh/.test(agent) && touchPoints > 1)) return 'ios';
    return /Android/.test(agent) ? 'android' : 'computer';
}

export const platform = platformOf(navigator.userAgent, navigator.maxTouchPoints);

/** True when the app was opened from the Home Screen or as an installed app. */
export const isInstalled = (): boolean =>
    (navigator as Navigator & { standalone?: boolean }).standalone === true ||
    matchMedia('(display-mode: standalone)').matches;

/** True once it is known that nothing stored here outlives this window. */
export const inPrivate = ref(false);
void isPrivate().then((yes) => (inPrivate.value = yes));

/** What Chrome and Edge give a page that can be installed. */
interface InstallEvent extends Event {
    prompt(): Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

/** Asks the browser to install the app; null where only the person can do it, in the browser's menu. */
export const install = shallowRef<(() => Promise<boolean>) | null>(null);

export function watchInstall(): void {
    addEventListener('beforeinstallprompt', (e) => {
        // The browser's own bar would come at a moment nobody chose.
        e.preventDefault();
        install.value = async () => {
            const { outcome } = await (e as InstallEvent).prompt();
            install.value = null;
            return outcome === 'accepted';
        };
    });
    addEventListener('appinstalled', () => (install.value = null));
}
