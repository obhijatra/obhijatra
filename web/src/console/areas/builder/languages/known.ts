// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Option } from '@/ui/options';
import { locale } from '@/lib/i18n';

// Languages to choose from, by their codes. The browser knows their names. Every other language can be written.
const CODES =
    'en bn hi ur ar fr es pt sw ne my ta te ml si pa gu mr or as sat ccp rhg ps fa ku tr ru uk am so ha yo ig zu ' +
    'rw om ti ln mg km lo vi id ms fil th zh ht';

const nameIn = (language: string, code: string): string | undefined => {
    try {
        const name = new Intl.DisplayNames([language], { type: 'language', fallback: 'none' }).of(code);
        return name === code ? undefined : name;
    } catch {
        return undefined;
    }
};

/** Their names as they stand in the headers of a form, "Bangla (bn)", with the name that the reader knows. */
export const knownLanguages = (): Option[] =>
    CODES.split(' ').flatMap((code) => {
        const english = nameIn('en', code);
        if (!english) return [];
        const names = new Set([nameIn(code, code), nameIn(locale.value, code)]);
        names.delete(english);
        names.delete(undefined);
        return [
            { value: `${english} (${code})`, label: `${english} (${code})`, hint: [...names].join(' · ') },
        ];
    });
