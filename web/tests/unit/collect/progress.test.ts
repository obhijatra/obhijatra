// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { beforeAll, describe, expect, it } from 'vitest';
import type { RecordProgress, RecordSummary, SyncState } from '@/device';
import { words as deviceWords } from '@/device/wording';
import { draftNote, recordLine, standing, titleOf, whyWaiting } from '@/collect/state/progress';
import { t } from '@/collect/words';
import { common } from '@/lib/i18n/common';
import { setLocale } from '@/lib/i18n/strings';

const state = (more: Partial<SyncState> = {}): SyncState => ({
    connection: 'good',
    activity: 'idle',
    locked: false,
    unsent: 0,
    attention: 0,
    drafts: 0,
    progress: new Map(),
    formFilesMissing: 0,
    lastSync: 1,
    lastContact: 1,
    error: null,
    nextTry: 0,
    clockSkewMs: null,
    offlineTooLong: false,
    refused: '',
    movedTo: '',
    updateNeeded: false,
    keysChanged: [],
    ...more,
});
const record = (more: Partial<RecordSummary> = {}) =>
    ({ id: 'r', state: 'waiting', reason: '', sent: 0, size: 0, review: '', ...more }) as RecordSummary;
const way = (more: Partial<RecordProgress> = {}): RecordProgress => ({
    state: 'waiting',
    sent: 0,
    size: 1_000_000,
    reason: '',
    nextAt: 0,
    byHand: false,
    ...more,
});

beforeAll(async () => {
    await Promise.all([common.load(), t.load(), deviceWords.load()]);
});

describe('the line at the top', () => {
    it('says first what a person has to do', () => {
        const s = state({ unsent: 3, attention: 1, connection: 'offline' });
        expect(standing(s)).toEqual({ state: 'attention', text: '1 record needs your attention' });
    });

    it('does not say that everything is sent before the server has been reached', () => {
        expect(standing(state()).text).toBe('Everything is sent');
        expect(standing(state({ lastSync: 0 })).text).toBe('Not connected with the server yet');
        expect(standing(state({ connection: 'offline' })).text).toBe('No connection. You can go on working');
        expect(standing(state({ formFilesMissing: 2 })).text).toBe('Forms are being fetched');
    });

    it('counts what waits, with and without a connection', () => {
        expect(standing(state({ unsent: 2 })).text).toBe('2 records waiting to be sent');
        const cut = standing(state({ unsent: 1, connection: 'offline' }));
        expect(cut).toEqual({
            state: 'offline',
            text: 'No connection. 1 record waits safely on this device',
        });
    });
});

describe('why something waits', () => {
    it('names the connection, or when it is tried again', () => {
        expect(whyWaiting(state({ connection: 'weak' }))).toMatch(/connection is weak/);
        expect(whyWaiting(state({ nextTry: Date.now() }))).toMatch(/tries again at/);
        expect(whyWaiting(state())).toMatch(/in a moment/);
        expect(whyWaiting(state({ connection: 'fair' }))).toMatch(/piece by piece/);
        const progress = new Map([['r', way({ byHand: true })]]);
        expect(whyWaiting(state({ progress }))).toMatch(/only when you press/);
    });
});

describe('a finished record', () => {
    it('is sent only when the server has signed for it', () => {
        const all = way({ sent: 1_000_000 });
        expect(recordLine(record(), all, state()).text).toBe('Files are still to be sent');
        expect(recordLine(record({ state: 'sent' }), undefined, state()).text).toBe('Sent');
    });

    it('shows how much of it has arrived', () => {
        const line = recordLine(record(), way({ state: 'sending', sent: 250_000 }), state());
        expect(line).toMatchObject({ state: 'sending', share: 0.25, note: '250 kB of 1 MB' });
    });

    it('says why the server refused it', () => {
        const line = recordLine(record({ state: 'attention', reason: 'not_allowed' }), undefined, state());
        expect(line.note).toMatch(/You may not fill in this form/);
    });

    it('can be made again when the copy that was to be sent is lost', () => {
        const line = recordLine(record({ state: 'attention', reason: 'damaged' }), undefined, state());
        expect(line.note).toMatch(/Press “Send again” to make a new one/);
    });

    it('waits for the person where the form says so', () => {
        const byHand = way({ byHand: true });
        expect(recordLine(record(), byHand, state()).text).toMatch(/until you press/);
    });
});

describe('a record that cannot be read any more', () => {
    it('is called damaged in every list, with what to do about it', () => {
        expect(titleOf(record({ title: 'House 7', damaged: false }))).toBe('House 7');
        expect(titleOf(record({ title: '', damaged: true }))).toBe('Damaged record');
        expect(draftNote(record({ damaged: false }), 'Survey, changed today')).toBe('Survey, changed today');
        expect(draftNote(record({ damaged: true }), 'Survey, changed today')).toMatch(
            /^Survey, changed today\. It cannot be read .* Tell your supervisor before you delete it\.$/,
        );
    });
});

describe('the question before somebody leaves a server', () => {
    it('names only what there is to lose', () => {
        const ask = (drafts: number, sent: number) => t('leave_text', { drafts, sent });
        expect(ask(0, 2)).toBe('2 sent records are deleted here. This cannot be undone.');
        expect(ask(1, 0)).toBe('1 draft is deleted here. This cannot be undone.');
        expect(ask(3, 1)).toBe('3 drafts and 1 sent record are deleted here. This cannot be undone.');
        expect(ask(0, 0)).toMatch(/^There are no drafts and no sent records/);
    });

    it('does so in Bangla too', async () => {
        await setLocale('bn');
        const ask = (drafts: number, sent: number) => t('leave_text', { drafts, sent });
        expect(ask(0, 2)).toBe('পাঠানো ২টি রেকর্ড এখান থেকে মুছে যাবে। এটি আর ফেরানো যাবে না।');
        expect(ask(1, 0)).toBe('১টি খসড়া এখান থেকে মুছে যাবে। এটি আর ফেরানো যাবে না।');
        expect(ask(3, 1)).toBe('৩টি খসড়া ও পাঠানো ১টি রেকর্ড এখান থেকে মুছে যাবে। এটি আর ফেরানো যাবে না।');
        expect(ask(0, 0)).not.toMatch(/[0-9০-৯]/);
        await setLocale('en');
    });
});
