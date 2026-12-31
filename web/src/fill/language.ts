// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Language } from '@/engine/types';

/** Languages written from right to left. */
const RIGHT_TO_LEFT = /^(?:ar|ckb|dv|fa|he|ps|sd|ug|ur|yi)\b/i;

/** Names that forms use without giving a language tag. */
const NAMED: Record<string, string> = {
    bangla: 'bn',
    bengali: 'bn',
    বাংলা: 'bn',
    english: 'en',
    french: 'fr',
    français: 'fr',
    spanish: 'es',
    español: 'es',
    portuguese: 'pt',
    hindi: 'hi',
    nepali: 'ne',
    arabic: 'ar',
    urdu: 'ur',
    burmese: 'my',
    swahili: 'sw',
};

/** What a browser needs to choose the right voice, letters and direction for the words of a form. */
export interface Speech {
    readonly lang: string | undefined;
    readonly dir: 'ltr' | 'rtl' | 'auto';
}

export function speechOf(languages: readonly Language[], name: string): Speech {
    const language = languages.find((l) => l.name === name);
    const lang = language?.tag ?? NAMED[name.trim().toLowerCase()];
    if (lang === undefined) return { lang, dir: 'auto' };
    return { lang, dir: RIGHT_TO_LEFT.test(lang) ? 'rtl' : 'ltr' };
}

/** `বাংলা (bn)` as people call it. */
export function languageName(name: string): string {
    return name.replace(/\s*\([\w-]+\)\s*$/, '') || name;
}
