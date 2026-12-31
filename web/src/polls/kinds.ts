// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import {
    iconBallot,
    iconChat,
    iconChecklist,
    iconForum,
    iconLightbulb,
    iconListAlt,
    iconQuiz,
    iconStar,
    iconTextFields,
} from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import type { Kind } from './room';
import { w } from './words';

/** The picture of each kind, the same for hosts and participants. */
export const KIND_ICONS: Record<Kind, IconShape> = {
    choice: iconBallot,
    quiz: iconQuiz,
    words: iconTextFields,
    text: iconChat,
    rating: iconStar,
    ranking: iconListAlt,
    questions: iconForum,
    ideas: iconLightbulb,
    survey: iconChecklist,
};

export const kindIcon = (kind: string): IconShape => KIND_ICONS[kind as Kind] ?? iconBallot;

/** Its name, or nothing for one that a newer server knows and this page does not. */
export function kindName(kind: string): string {
    const key = `kind_${kind}`;
    return w.has(key) ? w(key) : '';
}
