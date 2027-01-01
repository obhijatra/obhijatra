// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSession, Language } from '@/engine/types';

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
    العربية: 'ar',
    urdu: 'ur',
    اردو: 'ur',
    persian: 'fa',
    farsi: 'fa',
    dari: 'fa',
    فارسی: 'fa',
    pashto: 'ps',
    پښتو: 'ps',
    hebrew: 'he',
    עברית: 'he',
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

/** The first letter is Arabic, Hebrew or of one of their neighbours. */
const FIRST_FROM_RIGHT = /^\P{L}*(?=\p{L})[\u0590-\u08FF\uFB1D-\uFDFF\uFE70-\uFEFC]/u;

/** Where most forms do not name their language, the words tell; without any letter, null. */
export function turnsIn({ dir }: Speech, words: string): boolean | null {
    if (dir !== 'auto') return dir === 'rtl';
    return /\p{L}/u.test(words) ? FIRST_FROM_RIGHT.test(words) : null;
}

/** Whether the page runs from right to left: as its first words do. */
export function turns(speech: Speech, session: FormSession): boolean {
    const first = session.outline.find(({ node }) => node.label?.plain);
    return turnsIn(speech, first?.node.label?.plain ?? '') ?? false;
}

/** `বাংলা (bn)` as people call it. */
export function languageName(name: string): string {
    return name.replace(/\s*\([\w-]+\)\s*$/, '') || name;
}
