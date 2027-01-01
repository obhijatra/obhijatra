// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { LinkSettings, PublicLinkOut } from '@/lib/api/types.gen';
import type { IconShape } from '@/ui/icons/shape';
import { iconBlock, iconCheckCircle, iconLinkOff, iconPause, iconSchedule } from '@/ui/icons/icons';
import type { Tone } from '@/ui/states';
import { l } from './words';

// A link by which people without an account answer a form (contracts/public-v1.md).

/** How a new link begins; the server has the same (links.DefaultSettings). */
export const fresh = (): LinkSettings => ({
    mode: 'open',
    opens_at: 0,
    closes_at: 0,
    max_records: 0,
    per_hour: 60,
    question: false,
    keep_drafts: true,
    share_lists: false,
    max_file_mb: 20,
    intro: '',
    thanks: '',
    follow: '',
    list: '',
    prefill: {},
});

export type Mode = 'open' | 'once' | 'person';
export const MODES = ['open', 'once', 'person'] as const;
export const modeText = (mode: string) => l(`mode_${mode as Mode}`);

type State = 'active' | 'paused' | 'revoked' | 'blocked' | 'early' | 'over' | 'full';
const LOOKS: Record<State, [Tone, IconShape]> = {
    active: ['success', iconCheckCircle],
    paused: ['warning', iconPause],
    revoked: ['neutral', iconLinkOff],
    blocked: ['warning', iconBlock],
    early: ['info', iconSchedule],
    over: ['neutral', iconSchedule],
    full: ['neutral', iconBlock],
};

export function stateOf(link: PublicLinkOut, now = Date.now()): State {
    const { opens_at: opens, closes_at: closes, max_records: most } = link.settings;
    if (link.status !== 'active') return link.status as State;
    if (link.blocked) return 'blocked';
    if (closes && closes <= now) return 'over';
    if (most && link.records >= most) return 'full';
    return opens > now ? 'early' : 'active';
}

/** Whether people can answer by a link now, for a StatusChip. */
export function linkLook(link: PublicLinkOut) {
    const state = stateOf(link);
    const [tone, icon] = LOOKS[state];
    return { tone, icon, text: l(`state_${state}`) };
}

/** Makes the links of all rows that have none yet. The server makes some thousand at a time. */
export async function makePeople(link: string): Promise<number> {
    for (let all = 0; ;) {
        // Asked again, this makes only those that are still missing.
        const attempt = new Attempt();
        const { made, more } = await call('POST /api/v1/links/{link}/people', { path: { link }, attempt });
        all += made;
        if (!more) return all;
    }
}

/** The address of a form with first answers and a language (contracts/public-v1.md, section 1). */
export function withAnswers(url: string, answers: readonly [path: string, value: string][], language = '') {
    const more = new URLSearchParams(language ? { lang: language } : {});
    for (const [path, value] of answers) if (path && value.trim()) more.append(`d[${path}]`, value.trim());
    // Square brackets are allowed here and make the address easier to read.
    const text = more.toString().replaceAll('%5B', '[').replaceAll('%5D', ']').replaceAll('%2F', '/');
    return text ? `${url}?${text}` : url;
}
