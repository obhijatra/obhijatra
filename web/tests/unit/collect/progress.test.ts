// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { beforeAll, describe, expect, it } from 'vitest';
import type { FormSummary, RecordProgress, RecordSummary, SyncState } from '@/device';
import { words as deviceWords } from '@/device/wording';
import {
    comingNote,
    draftNote,
    isAllDone,
    recordLine,
    sentState,
    sheetText,
    standing,
    titleOf,
    waitsForWifi,
    whyWaiting,
} from '@/collect/state/progress';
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
    formFilesLarge: false,
    filesHeld: false,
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
const now = Date.now();
const way = (more: Partial<RecordProgress> = {}): RecordProgress => ({
    state: 'waiting',
    sent: 0,
    size: 1_000_000,
    reason: '',
    nextAt: 0,
    byHand: false,
    largeOnly: false,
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

    it('says that forms are being fetched only when that can be so', () => {
        const forms = { formFilesMissing: 2 };
        expect(standing(state({ ...forms, connection: 'offline' })).text).toMatch(/^No connection/);
        for (const connection of ['weak', 'checking'] as const)
            expect(standing(state({ ...forms, connection })).text).toBe('Some forms are not complete yet');
        const large = { ...forms, formFilesLarge: true };
        expect(standing(state(large)).text).toBe('Forms are being fetched');
        const held = standing(state({ ...large, filesHeld: true }));
        expect(held).toEqual({ state: 'waiting', text: 'Files of forms wait for Wi-Fi' });
        // The small ones come over mobile data.
        expect(standing(state({ ...forms, filesHeld: true })).text).toBe('Forms are being fetched');
    });

    it('is not green for a device that has to be connected again', () => {
        const s = state({ refused: 'device_revoked' });
        expect(standing(s)).toEqual({ state: 'attention', text: 'Not connected with the server any more' });
        // What waits goes on being sent.
        expect(standing({ ...s, unsent: 1 }).text).toBe('1 record waiting to be sent');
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

    it('asks for a new code when the server does not know the device any more', () => {
        const s = state({ refused: 'unknown_device', unsent: 1, nextTry: 1 });
        expect(whyWaiting(s)).toMatch(/^Your records stay here\. Ask for a new code/);
        expect(whyWaiting({ ...s, refused: 'device_revoked' })).toMatch(/tries again at/);
    });

    it('does not promise that it starts in a moment while every record has a wait of its own', () => {
        const at = Date.UTC(2026, 11, 31, 6);
        const waits = (...times: number[]) =>
            state({ progress: new Map(times.map((nextAt, i) => [`r${i}`, way({ nextAt })])) });
        expect(whyWaiting(waits(at + 600_000, at + 60_000), at)).toMatch(/tries again at/);
        expect(whyWaiting(waits(at + 600_000, 0), at)).toMatch(/in a moment/);
    });
});

describe('what waits for Wi-Fi', () => {
    const [small, large] = [way(), way({ largeOnly: true, sent: 1000, nextAt: 0 })];
    const held = (...all: RecordProgress[]) =>
        state({ filesHeld: true, progress: new Map(all.map((p, i) => [`r${i}`, p])) });

    it('is only a record of which nothing but large files is left', () => {
        const s = held(small, large);
        expect(recordLine(record(), large, s).text).toBe('Large files wait for Wi-Fi');
        expect(recordLine(record(), way({ sent: 1000 }), s).text).toBe('Files are still to be sent');
        expect(recordLine(record(), small, s).text).toBe('Ready to send');
        const line = recordLine(record(), large, state({ progress: s.progress }));
        expect(line.text).toBe('Files are still to be sent');
    });

    it('is the reason only when it is so for all, however good the connection', () => {
        expect(whyWaiting(held(small, large))).toMatch(/in a moment/);
        expect(whyWaiting(held(large))).toMatch(/^Large files wait for Wi-Fi/);
        expect(whyWaiting({ ...held(large), connection: 'weak' })).toMatch(/^Large files wait for Wi-Fi/);
        expect(whyWaiting({ ...held(large), connection: 'offline' })).toMatch(/no connection/);
        expect(whyWaiting({ ...held(large), filesHeld: false })).toMatch(/in a moment/);
    });

    it('is said also of a record that is sent by hand, for pressing "Send now" does not help it', () => {
        const byHand = { ...large, byHand: true };
        const line = recordLine(record(), byHand, held(byHand));
        expect(line.text).toBe('Large files wait for Wi-Fi');
        expect(line.note).toBe('1 kB of 1 MB are already there. When you have Wi-Fi, press “Send now”.');
        expect(whyWaiting(held(byHand))).toMatch(
            /^Large files wait for Wi-Fi. When you have it, press “Send now”/,
        );
        // With Wi-Fi, or while its answers are missing, pressing is all it needs.
        const rest = { ...small, byHand: true };
        for (const [p, s] of [
            [byHand, { ...held(byHand), filesHeld: false }],
            [rest, held(rest)],
        ] as const) {
            expect(recordLine(record(), p, s).text).toBe('Waits until you press “Send now”');
            expect(recordLine(record(), p, s).note).not.toMatch(/Wi-Fi/);
            expect(whyWaiting(s)).toBe('These records are sent only when you press “Send now”.');
        }
        expect(whyWaiting(held(byHand, rest))).toMatch(/^These records are sent only when you press/);
    });

    it('does not hide when another record is tried again', () => {
        const at = Date.UTC(2026, 11, 31, 6);
        const later = way({ nextAt: at + 600_000 });
        for (const connection of ['good', 'fair'] as const) {
            const s = { ...held(large, later), connection };
            expect(whyWaiting(s, at)).toMatch(/tries again at/);
        }
        expect(whyWaiting(held(large, later, small), at)).toMatch(/in a moment/);
    });

    it('can be sent over mobile data, records as well as forms', () => {
        expect(waitsForWifi(held(large, small))).toBe(true);
        expect(waitsForWifi(held(small))).toBe(false);
        expect(waitsForWifi(state({ filesHeld: true, formFilesMissing: 1, formFilesLarge: true }))).toBe(
            true,
        );
        expect(waitsForWifi(state({ formFilesMissing: 1, formFilesLarge: true }))).toBe(false);
    });

    it('is said of each form that is not complete', () => {
        const form = (more: Partial<FormSummary>) => ({ ready: null, missing: 0, ...more }) as FormSummary;
        const film = form({ missing: 12_000_000, largeOnly: true });
        expect(comingNote(film, state())).toBe('Being fetched, 12 MB to go');
        expect(comingNote(film, held())).toBe('Not complete yet. 12 MB wait for Wi-Fi.');
        expect(comingNote({ ...film, largeOnly: false }, held())).toBe('Being fetched, 12 MB to go');
        for (const connection of ['offline', 'weak'] as const)
            expect(comingNote(film, state({ connection }))).toBe(
                'Not complete yet. The rest comes when the connection is good enough.',
            );
        expect(comingNote(form({}), state())).toBe('Being fetched');
        const newer = { ...film, ready: 'v1' };
        expect(comingNote(newer, state())).toBe('A newer version is being fetched');
        expect(comingNote(newer, held())).toBe('A newer version is not complete yet');
        expect(comingNote(form({ ready: 'v1' }), held())).toBe('');
    });
});

describe('the sheet about sending', () => {
    it('says that all is well only when nothing needs a person or is missing', () => {
        expect(isAllDone(state())).toBe(true);
        for (const not of [
            { unsent: 1 },
            { unsent: 1, attention: 1 },
            { formFilesMissing: 1 },
            { error: 'busy' },
            { refused: 'device_revoked' },
        ] as const)
            expect(isAllDone(state(not))).toBe(false);
    });

    it('says why something waits, then what needs a person, then what is missing', () => {
        const needs = { unsent: 1, attention: 1 };
        expect(sheetText(state({ ...needs, unsent: 2 }))).toMatch(/in a moment/);
        expect(sheetText(state(needs))).toMatch(/^Some records need your attention.*Outbox/);
        expect(sheetText(state({ formFilesMissing: 1 }))).toMatch(/not complete yet/);
        const large = { formFilesMissing: 1, formFilesLarge: true, filesHeld: true };
        expect(sheetText(state(large))).toMatch(/Large files of forms wait for Wi-Fi/);
        expect(sheetText(state())).toMatch(/^Nothing is waiting/);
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

    it('is not shown in green when the server has lost it', () => {
        expect(sentState(record({ state: 'sent' }))).toEqual({ state: 'sent', text: 'Sent' });
        const gone = { state: 'attention', text: 'Not on the server any more' };
        expect(sentState(record({ state: 'sent', gone: true }))).toEqual(gone);
        expect(recordLine(record({ state: 'sent', gone: true }), undefined, state())).toMatchObject(gone);
        expect(sentState(record({ state: 'sent', review: 'has_issues' })).text).toBe('Has issues');
    });

    it('waits for the person where the form says so', () => {
        const byHand = way({ byHand: true });
        expect(recordLine(record(), byHand, state()).text).toMatch(/until you press/);
        // Also when it was pressed before and only a part got through.
        const part = recordLine(record(), { ...byHand, sent: 250_000 }, state());
        expect(part.text).toMatch(/until you press/);
        expect(part.note).toMatch(/250 kB of 1 MB/);
    });
});

describe('a record that cannot be read any more', () => {
    it('is called damaged in every list, with what to do about it', () => {
        expect(titleOf(record({ title: 'House 7', damaged: false }))).toBe('House 7');
        expect(titleOf(record({ title: '', damaged: true }))).toBe('Damaged record');
        expect(draftNote(record({ damaged: true, updatedAt: now }), 'Survey', now)).toMatch(
            /^Survey, changed now\. It cannot be read .* Tell your supervisor before you delete it\.$/,
        );
    });
});

describe('a draft in a list', () => {
    it('says of which form it is, when it was changed, and whether it corrects a record', () => {
        const note = (replaces: string) => draftNote(record({ replaces, updatedAt: now }), 'Survey', now);
        expect(note('')).toBe('Survey, changed now');
        expect(note('uuid:1')).toBe('Correction · Survey, changed now');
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
