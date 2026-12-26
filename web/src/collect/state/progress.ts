// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RecordProgress, RecordSummary, SyncState } from '@/device';
import { reasonText } from '@/device/wording';
import { formatBytes, formatTime } from '@/lib/i18n/format';
import type { RecordState } from '@/ui/states';
import { t } from '../words';
import { filesHeld } from './settings';

// How sending goes, in the words the screens use. What needs the person comes before what goes on by
// itself, and nothing is said to be sent before the server has signed for it.

export interface Standing {
    state: RecordState;
    text: string;
}

const noConnection = (s: SyncState) => s.connection === 'offline';

/** What to call a record. Nobody knows the title of one that cannot be read any more. */
export const titleOf = (r: Pick<RecordSummary, 'title' | 'damaged'>): string =>
    r.damaged ? t('damaged_record') : r.title;

/** What stands below a draft in a list, with what to do about one that cannot be read any more. */
export const draftNote = (r: Pick<RecordSummary, 'damaged'>, about: string): string =>
    r.damaged ? t('damaged_draft', { about }) : about;

/** The line at the top of every main page. */
export function standing(s: SyncState): Standing {
    const waiting = s.unsent - s.attention;
    const sending = [...s.progress.values()].filter((p) => p.state === 'sending').length;
    if (s.attention > 0) return { state: 'attention', text: t('line_attention', { n: s.attention }) };
    if (sending > 0 && s.activity === 'sending')
        return { state: 'sending', text: t('line_sending', { n: waiting }) };
    if (waiting > 0) {
        if (noConnection(s)) return { state: 'offline', text: t('line_offline_waiting', { n: waiting }) };
        return { state: 'waiting', text: t('line_waiting', { n: waiting }) };
    }
    if (s.formFilesMissing > 0) return { state: 'waiting', text: t('line_forms_coming') };
    if (noConnection(s)) return { state: 'offline', text: t('line_offline') };
    if (s.lastSync === 0) return { state: 'waiting', text: t('line_never') };
    return { state: 'sent', text: t('line_sent') };
}

/** Why nothing is being sent although something waits, for the sheet behind the line. */
export function whyWaiting(s: SyncState): string {
    if (s.activity === 'sending') return t('why_sending');
    const waiting = [...s.progress.values()].filter((p) => p.state === 'waiting');
    if (waiting.length > 0 && waiting.every((p) => p.byHand)) return t('why_by_hand');
    switch (s.connection) {
        case 'offline':
            return t('why_offline');
        case 'weak':
            return t('why_weak');
        case 'checking':
            return t('why_checking');
        default:
            if (filesHeld.value) return t('why_wifi');
            if (s.nextTry > 0) return t('why_later', { time: formatTime(s.nextTry) });
            return t(s.connection === 'fair' ? 'why_fair' : 'why_soon');
    }
}

export interface RecordLine extends Standing {
    /** What to know or do about it; "" if nothing. */
    note: string;
    /** From 0 to 1 while its bytes are on their way. */
    share: number | null;
}

/** How far a finished record has come. */
export function recordLine(
    r: RecordSummary,
    p: RecordProgress | undefined,
    s: SyncState,
    now = Date.now(),
): RecordLine {
    if (r.state === 'sent') return { state: 'sent', text: t('state_sent'), note: reasonText(r), share: null };
    if (r.state === 'attention')
        return { state: 'attention', text: t('state_attention'), note: reasonText(r), share: null };
    const size = p?.size ?? r.size;
    const sent = p?.sent ?? r.sent;
    const share = size > 0 && sent > 0 ? sent / size : null;
    const amount = t('part_of', { part: formatBytes(sent), whole: formatBytes(size) });
    if (p?.state === 'sending')
        return { state: 'sending', text: t('state_sending'), note: share === null ? '' : amount, share };
    const reason = p?.reason ? reasonText({ state: 'waiting', reason: p.reason }) : '';
    const already = share === null ? '' : t('already_there', { amount });
    const line = (text: string, state: RecordState = 'waiting'): RecordLine => ({
        state,
        text,
        note: [already, reason].filter(Boolean).join(' '),
        share,
    });
    if (p?.byHand && !share) return line(t('state_by_hand'));
    if (noConnection(s)) return line(t('state_offline'), 'offline');
    if (s.connection === 'weak') return line(t('state_weak'));
    if (p && p.nextAt > now) return line(t('state_later', { time: formatTime(p.nextAt) }));
    // The office sees the record only when the last file is there.
    if (share !== null) return line(t(filesHeld.value ? 'state_wifi' : 'state_files'));
    return line(t('state_waiting'));
}

/** What the office made of a sent record. */
export function reviewState(r: RecordSummary): RecordState {
    const known: RecordState[] = ['has_issues', 'approved', 'rejected'];
    return known.find((k) => k === r.review) ?? 'sent';
}
