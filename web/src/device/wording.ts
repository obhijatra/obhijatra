// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What to tell people about this layer's error codes and the server's reasons, for screens to import
// by itself: everything else here works without wording.
import type en from '../../../strings/device.en.json';
import { strings } from '@/lib/i18n/strings';
import { codeOf } from './errors';
import type { RecordSummary } from './vault/records';

/** Await words.load() before showing anything of this. */
export const words = strings<typeof en>('device');

/** What went wrong and what to do about it. */
export const deviceErrorText = (error: unknown): string => words(codeOf(error));

/** Why a record waits, needs attention, or is looked at by the office. "" if nothing is wrong. */
export function reasonText({ state, reason }: Pick<RecordSummary, 'state' | 'reason'>): string {
    if (!reason) return '';
    if (state === 'waiting' && words.has(reason)) return words(reason);
    const key = `reason_${reason}`;
    return words(words.has(key) ? key : 'reason_unknown');
}
