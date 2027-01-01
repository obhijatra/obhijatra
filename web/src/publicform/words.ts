// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../strings/public.en.json';
import { strings } from '@/lib/i18n/strings';
import { Refusal } from './server';

/** What somebody reads who answers by a link. */
export const w = strings<typeof en>('public');

/** Why something did not work, by the code of the server or of this page. */
export function whyText(code: string): string {
    const key = `why_${code}`;
    return w.has(key) ? w(key) : w('why_unknown');
}

/** For the screens of the form, which show what sending was refused with. */
export const wordsOf = (e: unknown): string | null => (e instanceof Refusal ? whyText(e.code) : null);
