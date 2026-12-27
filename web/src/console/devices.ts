// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { DeviceOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import { t } from './words';

/** What a device is called on screen: its model where the app knows it, or else its kind. */
export const deviceName = (d: Pick<DeviceOut, 'platform' | 'model' | 'os'>): string =>
    d.model.trim() || t(d.platform === 'android' ? 'device_android' : 'device_web');

const BROWSERS: [RegExp, string][] = [
    [/\bEdgA?\//, 'Edge'],
    [/\bOPR\//, 'Opera'],
    [/\bSamsungBrowser\//, 'Samsung Internet'],
    [/\b(Firefox|FxiOS)\//, 'Firefox'],
    [/\b(Chrome|CriOS)\//, 'Chrome'],
    [/\bSafari\//, 'Safari'],
];
const SYSTEMS: [RegExp, string][] = [
    [/\b(iPhone|iPad)\b/, 'iOS'],
    [/\bAndroid\b/, 'Android'],
    [/\bWindows\b/, 'Windows'],
    [/\bCrOS\b/, 'ChromeOS'],
    [/\bMac OS X\b/, 'macOS'],
    [/\bLinux\b/, 'Linux'],
];
const named = (list: [RegExp, string][], ua: string) => list.find(([r]) => r.test(ua))?.[1];

/** "Firefox on Windows", from what a browser says about itself. */
export function browserName(userAgent: string): string {
    const browser = named(BROWSERS, userAgent);
    const system = named(SYSTEMS, userAgent);
    if (browser && system) return t('browser_on', { browser, system });
    return browser ?? system ?? common('other');
}
