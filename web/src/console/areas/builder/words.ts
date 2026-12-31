// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type choicesEn from '../../../../../strings/builder_choices.en.json';
import type en from '../../../../../strings/builder.en.json';
import type questionEn from '../../../../../strings/builder_question.en.json';
import type rulesEn from '../../../../../strings/builder_rules.en.json';
import type savingEn from '../../../../../strings/builder_saving.en.json';
import { strings } from '@/lib/i18n';
import { draftWords } from '../forms/words';

/** The page itself: the outline, adding, moving, the keys. */
export const b = strings<typeof en>('builder');
/** The panel of one question, group or repeat, and the names of all types. */
export const q = strings<typeof questionEn>('builder_question');
/** Lists of choices, languages, settings of the form, and the lists that a form makes. */
export const c = strings<typeof choicesEn>('builder_choices');
/** Conditions and calculations. */
export const r = strings<typeof rulesEn>('builder_rules');
/** Saving, two people at once, problems. */
export const s = strings<typeof savingEn>('builder_saving');

export const builderWords = {
    load: async () => {
        await Promise.all([b, q, c, r, s, draftWords].map((words) => words.load()));
    },
};
