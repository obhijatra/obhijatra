// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LiveContent, LiveTotals } from '@/lib/api/types.gen';
import { formatList, formatNumber, formatPercent } from '@/lib/i18n/format';
import { w } from '../words';

/** How many of the first are said. A screen reader finds the others on the page. */
const MOST = 5;

/** The main results in one sentence, for whoever listens to the page. Empty while there are none. */
export function resultsInWords(
    kind: string,
    content: LiveContent,
    totals: LiveTotals | null | undefined,
): string {
    if (!totals || totals.few || !totals.people) return '';
    const options = content.options ?? [];
    const name = (id: string) =>
        options.find((o) => o.id === id)?.text ||
        w('picture_n', { n: options.findIndex((o) => o.id === id) + 1 });
    const first = (of: Record<string, number> = {}) =>
        Object.entries(of)
            .sort((a, b) => b[1] - a[1])
            .slice(0, MOST);
    switch (kind) {
        case 'choice':
        case 'quiz': {
            const votes = first(totals.votes).map(
                ([id, n]) =>
                    `${name(id)} ${content.figures === 'count' ? w('votes_n', { n }) : formatPercent(n / totals.people)}`,
            );
            return votes.length ? w('say_results', { results: formatList(votes) }) : '';
        }
        case 'words': {
            const words = (totals.words ?? []).slice(0, MOST).map((x) => x.text);
            return words.length ? w('say_words', { words: formatList(words) }) : '';
        }
        case 'rating':
            return w('say_mean', {
                mean: formatNumber(totals.mean ?? 0, { maximumFractionDigits: 1 }),
                n: content.steps ?? 5,
            });
        case 'ranking':
            return w('say_order', { order: formatList(first(totals.points).map(([id]) => name(id))) });
    }
    return '';
}
