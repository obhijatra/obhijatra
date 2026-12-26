// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type changesEn from '../../../../../strings/changes.en.json';
import type converterEn from '../../../../../strings/converter.en.json';
import type guideEn from '../../../../../strings/forms_guide.en.json';
import type en from '../../../../../strings/forms.en.json';
import { strings } from '@/lib/i18n';

export const f = strings<typeof en>('forms');
/** What the converter says about a spreadsheet; asked for by the pages that show it. */
export const converted = strings<typeof converterEn>('converter');
/** What changed between two versions. */
export const changed = strings<typeof changesEn>('changes');

/** For the pages about a draft. */
export const draftWords = {
    load: async () => {
        await Promise.all([converted.load(), changed.load()]);
    },
};

/** The guide "Your first form". What a column or a type means is said in the converter's words. */
export const g = strings<typeof guideEn>('forms_guide');

export const guideWords = {
    load: async () => {
        await Promise.all([g.load(), converted.load()]);
    },
};
