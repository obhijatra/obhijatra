// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { MenuItem } from '@/ui/menu';
import { w } from './words';

/** The reactions that the server knows, as people see them on every phone. */
export const REACTIONS = {
    thumb: '👍',
    heart: '❤️',
    laugh: '😂',
    wow: '😮',
    clap: '👏',
} as const;
export type Reaction = keyof typeof REACTIONS;

export const reactionName = (r: Reaction): string => w(`react_${r}`);

/** Those that somebody has given, the most frequent first. */
export const given = (counts: Record<string, number> | undefined): [Reaction, number][] =>
    (Object.entries(counts ?? {}) as [Reaction, number][])
        .filter(([r, n]) => r in REACTIONS && n > 0)
        .sort((a, b) => b[1] - a[1]);

export const reactionItems = (now: string): MenuItem[] =>
    (Object.keys(REACTIONS) as Reaction[]).map((r) => ({
        id: r,
        label: `${REACTIONS[r]} ${reactionName(r)}`,
        ...(now === r && { note: w('react_yours') }),
    }));
