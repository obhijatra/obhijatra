// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSummary, RecordProgress, RecordSummary, SyncState } from '@/device';
import { reasonText } from '@/device/wording';
import { formatBytes, formatRelative, formatTime } from '@/lib/i18n/format';
import type { RecordState } from '@/ui/states';
import { t } from '../words';

// How sending goes, in the words the screens use. What needs the person comes before what goes on by
// itself, and nothing is said to be sent before the server has signed for it.

export interface Standing {
    state: RecordState;
    text: string;
}

const noConnection = (s: SyncState) => s.connection === 'offline';
/** Only then are files of forms fetched. */
const goodEnough = (s: SyncState) => s.connection === 'good' || s.connection === 'fair';

/** What to call a record. Nobody knows the title of one that cannot be read any more. */
export const titleOf = (r: Pick<RecordSummary, 'title' | 'damaged'>): string =>
    r.damaged ? t('damaged_record') : r.title;

/** What stands below a draft in a list, with what to do about one that cannot be read any more. */
export function draftNote(
    r: Pick<RecordSummary, 'damaged' | 'replaces' | 'updatedAt'>,
    form: string,
    now: number,
): string {
    const when = formatRelative(r.updatedAt, now);
    const about = t(r.replaces ? 'correction_from' : 'draft_from', { form, when });
    return r.damaged ? t('damaged_draft', { about }) : about;
}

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
    // Why, and what to do about it, is in a notice on the first page.
    if (s.refused) return { state: 'attention', text: t('line_refused') };
    if (noConnection(s)) return { state: 'offline', text: t('line_offline') };
    if (s.formFilesMissing > 0) return { state: 'waiting', text: formsLine(s) };
    if (s.lastSync === 0) return { state: 'waiting', text: t('line_never') };
    return { state: 'sent', text: t('line_sent') };
}

const formsHeld = (s: SyncState) => s.filesHeld && s.formFilesMissing > 0 && s.formFilesLarge;

function formsLine(s: SyncState): string {
    if (formsHeld(s)) return t('line_forms_wifi');
    return t(goodEnough(s) ? 'line_forms_coming' : 'line_forms_missing');
}

/** Nothing but large files is left of it, and these have to wait for Wi-Fi. */
const isHeld = (p: RecordProgress | undefined, s: SyncState) => s.filesHeld && p?.largeOnly === true;

/** Why nothing is being sent although something waits. */
export function whyWaiting(s: SyncState, now = Date.now()): string {
    if (s.activity === 'sending') return t('why_sending');
    // Without a new code none of them can go.
    if (s.refused === 'unknown_device') return t('refused_unknown_device_text');
    const waiting = [...s.progress.values()].filter((p) => p.state === 'waiting');
    const own = waiting.filter((p) => !p.byHand);
    if (waiting.length > 0 && own.length === 0)
        return t(waiting.every((p) => isHeld(p, s)) ? 'why_by_hand_wifi' : 'why_by_hand');
    if (noConnection(s)) return t('why_offline');
    const free = own.filter((p) => !isHeld(p, s));
    if (own.length > 0 && free.length === 0) return t('why_wifi');
    // After a failure each record has a wait of its own.
    const next = free.length > 0 ? Math.min(...free.map((p) => p.nextAt)) : 0;
    const again = s.nextTry || (next > now ? next : 0);
    switch (s.connection) {
        case 'weak':
            return t('why_weak');
        case 'checking':
            return t('why_checking');
        default:
            if (again > 0) return t('why_later', { time: formatTime(again) });
            return t(s.connection === 'fair' ? 'why_fair' : 'why_soon');
    }
}

/** What the sheet behind the line says first. */
export function sheetText(s: SyncState): string {
    if (s.unsent > s.attention) return whyWaiting(s);
    if (s.attention > 0) return t('sync_attention');
    if (formsHeld(s)) return t('sync_forms_wifi');
    return t(s.formFilesMissing > 0 ? 'sync_forms_missing' : 'sync_nothing');
}

/** Nothing waits, nothing is missing, and nobody has to do anything. */
export const isAllDone = (s: SyncState): boolean =>
    s.unsent === 0 && s.formFilesMissing === 0 && !s.error && !s.refused;

/** Something would go now if large files were sent over mobile data. */
export const waitsForWifi = (s: SyncState): boolean =>
    formsHeld(s) || [...s.progress.values()].some((p) => p.state === 'waiting' && isHeld(p, s));

/** What is said of a form of which something is still to be fetched; "" if it is complete. */
export function comingNote(f: Pick<FormSummary, 'ready' | 'missing' | 'largeOnly'>, s: SyncState): string {
    const held = s.filesHeld && f.largeOnly;
    if (f.ready) {
        if (f.missing === 0) return '';
        return t(goodEnough(s) && !held ? 'form_newer' : 'form_newer_waits');
    }
    if (held) return t('form_wifi', { size: formatBytes(f.missing) });
    if (!goodEnough(s)) return t('form_waits');
    return f.missing > 0 ? t('form_coming', { size: formatBytes(f.missing) }) : t('form_coming_list');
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
    if (r.state === 'sent') return { ...sentState(r), note: reasonText(r), share: null };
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
    const held = isHeld(p, s);
    const press = held && p?.byHand ? t('press_with_wifi') : '';
    const line = (text: string, state: RecordState = 'waiting'): RecordLine => ({
        state,
        text,
        note: [already, press, reason].filter(Boolean).join(' '),
        share,
    });
    if (p?.byHand && !held) return line(t('state_by_hand'));
    if (noConnection(s)) return line(t('state_offline'), 'offline');
    if (held) return line(t('state_wifi'));
    if (s.connection === 'weak') return line(t('state_weak'));
    if (p && p.nextAt > now) return line(t('state_later', { time: formatTime(p.nextAt) }));
    // The office sees the record only when the last file is there.
    if (share !== null) return line(t('state_files'));
    return line(t('state_waiting'));
}

/** What the office made of a sent record says more than that it was sent. */
export function sentState(r: Pick<RecordSummary, 'review' | 'gone'>): Standing {
    if (r.gone) return { state: 'attention', text: t('state_gone') };
    const reviews = ['has_issues', 'approved', 'rejected'] as const;
    const review = reviews.find((k) => k === r.review);
    return review ? { state: review, text: t(`review_${review}`) } : { state: 'sent', text: t('state_sent') };
}
