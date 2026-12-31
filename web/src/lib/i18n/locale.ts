// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, readonly } from 'vue';

export const LOCALES = ['en', 'bn'] as const;
export type Locale = (typeof LOCALES)[number];

/** The digits a person reading Bangla wants: ০১২ or 012. English always uses 012. */
export type Digits = 'bengali' | 'latin';

const localeNow = ref<Locale>('en');
const digitsNow = ref<Digits>('bengali');

export const locale = readonly(localeNow);
export const digits = readonly(digitsNow);

/** Only strings.ts calls this, once the wording for the new language has arrived. */
export function switchLocale(l: Locale): void {
    localeNow.value = l;
}

export function switchDigits(d: Digits): void {
    digitsNow.value = d;
}

/** The name browsers know the current language by, for Intl. */
export function tag(): string {
    if (localeNow.value === 'en') return 'en-GB';
    return digitsNow.value === 'latin' ? 'bn-BD-u-nu-latn' : 'bn-BD-u-nu-beng';
}
