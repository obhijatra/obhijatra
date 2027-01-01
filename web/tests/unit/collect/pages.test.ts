// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import 'fake-indexeddb/auto';
import { type Component, createApp, h, nextTick } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import EarlierPage from '@/collect/pages/EarlierPage.vue';
import LeavePage from '@/collect/pages/LeavePage.vue';
import RecordPage from '@/collect/pages/RecordPage.vue';
import RecordRow from '@/collect/parts/RecordRow.vue';
import SyncSheet from '@/collect/parts/SyncSheet.vue';
import { engine, sync } from '@/collect/state/app';
import { t } from '@/collect/words';
import { DeviceError, type Earlier, type RecordProgress, type SyncState } from '@/device';
import { deviceErrorText, words as deviceWords } from '@/device/wording';
import { common, startStrings, wordErrors } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { snack } from '@/ui/snackbar';

/** What the device does with stores from before. */
const old = vi.hoisted(() => ({
    earlier: vi.fn(async (): Promise<Earlier[]> => []),
    openEarlier: vi.fn(),
    bringOver: vi.fn(),
}));
vi.mock('@/collect/state/app', async (original) => ({
    ...(await original<object>()),
    device: () => old,
}));

beforeAll(async () => {
    wordErrors((e) => (e instanceof DeviceError ? deviceErrorText(e) : null));
    await startStrings([common, errors, t, deviceWords]);
});

const state = (more: Partial<SyncState> = {}) =>
    ({
        connection: 'good',
        activity: 'idle',
        unsent: 0,
        attention: 0,
        drafts: 0,
        progress: new Map(),
        formFilesMissing: 0,
        filesHeld: false,
        lastSync: 1,
        lastContact: 1,
        error: null,
        nextTry: 0,
        refused: '',
        keysChanged: [],
        ...more,
    }) as SyncState;
const held = (unsent: number) =>
    state({
        unsent,
        filesHeld: true,
        progress: new Map([
            ['r', { state: 'waiting', nextAt: 0, byHand: false, largeOnly: true } as RecordProgress],
        ]),
    });

/** Sent once, approved at the office, and gone since the server was set up again. */
const lost = {
    id: 'r',
    title: 'House 7',
    state: 'sent',
    reason: 'device_revoked',
    review: 'approved',
    gone: true,
    sentAt: 1,
};

const settle = async () => {
    for (let i = 0; i < 8; i++) await nextTick();
};

let close = () => {};
afterEach(() => {
    close();
    engine.value = null;
    sync.value = null;
});

/** Shows a part of the app to somebody whose sending stands like this. */
async function show(part: Component, props: Record<string, unknown> = {}, now = state()) {
    const sendNow = vi.fn(async () => {});
    const none = async () => [];
    const vault = {
        person: 'me',
        unlocked: true,
        subscribe: () => () => {},
        pinTooShort: async () => false,
        records: { list: none, summary: async () => lost, open: () => Promise.reject(new Error()) },
        library: { unread: none, form: async () => null },
        files: { list: none },
    };
    engine.value = { vault, sendNow, formChoices: none } as never;
    sync.value = now;
    const host = document.body.appendChild(document.createElement('div'));
    const app = createApp({
        render: () => h(part, { ...props, ...(part === SyncSheet && { sync: sync.value }) }),
    });
    app.use(
        createRouter({
            history: createMemoryHistory(),
            routes: [{ path: '/:all(.*)*', component: { render: () => null } }],
        }),
    );
    app.mount(host);
    close = () => {
        app.unmount();
        host.remove();
    };
    await settle();
    const button = (text: string) =>
        [...document.querySelectorAll<HTMLElement>('button, a')].find((b) => b.textContent?.trim() === text);
    return { text: () => document.body.textContent ?? '', button, sendNow };
}

describe('the sheet about sending', () => {
    it('is green after a press only when nothing needs a person or is missing', async () => {
        const page = await show(SyncSheet, { open: true });
        page.button('Send now')!.click();
        await settle();
        expect(page.text()).toMatch(/Everything has been sent, and the forms are up to date/);
        for (const not of [{ unsent: 1, attention: 1 }, { formFilesMissing: 1 }]) {
            sync.value = state(not);
            await settle();
            expect(page.text()).not.toMatch(/Everything has been sent|Nothing is waiting\./);
        }
    });

    it('offers mobile data only for what waits for Wi-Fi, and only for once', async () => {
        const page = await show(SyncSheet, { open: true }, held(1));
        const choice = () => document.querySelector<HTMLInputElement>('input[type=checkbox]');
        choice()!.click();
        for (const overMobileData of [true, false]) {
            page.button('Send now')!.click();
            await settle();
            expect(page.sendNow).toHaveBeenLastCalledWith({ overMobileData });
        }
        sync.value = { ...held(1), filesHeld: false };
        await settle();
        expect(choice()).toBe(null);
    });
});

describe('the page to leave a server', () => {
    it('tells what is on its way from what needs the person', async () => {
        const page = await show(LeavePage, {}, state({ unsent: 3, attention: 1 }));
        expect(page.text()).toMatch(/1 record needs your attention/);
        expect(page.text()).toMatch(/2 finished records have not been sent/);
        expect(page.button('Go to the outbox')!.getAttribute('href')).toBe('/outbox');
        expect(page.button('Remove from this device')!.hasAttribute('disabled')).toBe(true);
    });

    it('does not offer to send what sending does not help', async () => {
        const page = await show(LeavePage, {}, state({ unsent: 1, attention: 1 }));
        expect(page.text()).not.toMatch(/not been sent/);
        expect(page.button('Send now')).toBe(undefined);
        expect(page.button('Remove from this device')!.hasAttribute('disabled')).toBe(true);
    });

    it('says why something still waits', async () => {
        const page = await show(LeavePage, {}, held(1));
        expect(page.text()).toMatch(/Large files wait for Wi-Fi/);
    });
});

describe('the page about records from before', () => {
    const store = (id: string): Earlier => ({
        id,
        name: 'Rina',
        siteName: 'Site',
        account: 'same',
        canOpen: true,
        waiting: 0,
        finishedFrom: 0,
        finishedTo: 0,
        drafts: 3,
        agreed: false,
    });

    /** Shows the page while these are here. */
    async function open(left: Earlier[]) {
        old.earlier.mockImplementation(async () => [...left]);
        old.openEarlier.mockReset();
        old.bringOver.mockReset();
        const page = await show(EarlierPage);
        const press = async () => {
            page.button('Bring them here')!.click();
            await settle();
            await settle();
        };
        return { ...page, press };
    }
    /** The office has the first one wiped when it is to be brought over. */
    const wipe = (left: Earlier[], code: 'wiped' | 'wiped_still_sent' = 'wiped') =>
        old.bringOver.mockImplementation(async () => {
            left.shift();
            throw new DeviceError(code);
        });

    it('says that the office had them deleted, not that everything is in the app', async () => {
        const left = [store('a')];
        const page = await open(left);
        wipe(left);
        await page.press();
        expect(page.text()).toMatch(/Nothing is left from before/);
        expect(page.text()).toMatch(/The office had your drafts and records from before deleted/);
        expect(page.text()).not.toMatch(/is in the app/);
    });

    it('says so as well when there is another store to go on with', async () => {
        const left = [store('a'), store('b')];
        const page = await open(left);
        wipe(left);
        await page.press();
        expect(page.text()).toMatch(/The office had your drafts and records from before deleted/);
        expect(page.button('Bring them here')).toBeDefined();
    });

    it('says without the old PIN that finished records are still sent although the office had the rest deleted', async () => {
        const left = [{ ...store('a'), canOpen: false, waiting: 2 }];
        const page = await open(left);
        wipe(left, 'wiped_still_sent');
        // Vue passes over a click in the same millisecond in which the button appeared.
        await new Promise((done) => setTimeout(done, 5));
        page.button('Send the finished records')!.click();
        await settle();
        await settle();
        expect(page.text()).toMatch(/had your drafts from before deleted.*are sent by themselves/);
        expect(page.text()).not.toMatch(/has to be filled in again/);
    });

    it('brings them at the first press, although the office had the store locked in that moment', async () => {
        const page = await open([store('a')]);
        old.bringOver.mockRejectedValueOnce(new DeviceError('locked'));
        await page.press();
        expect(old.openEarlier).toHaveBeenCalledTimes(2);
        expect(old.bringOver).toHaveBeenCalledTimes(2);
        expect(page.text()).not.toMatch(/The app is locked/);
        expect(snack.value?.text).toBe('What you had before is here now');
    });

    it('does not try for ever', async () => {
        const page = await open([store('a')]);
        old.bringOver.mockRejectedValue(new DeviceError('locked'));
        await page.press();
        expect(old.bringOver).toHaveBeenCalledTimes(2);
        expect(page.text()).toMatch(/The app is locked/);
    });
});

describe('a sent record in the outbox', () => {
    it('is not green when the server has lost it', async () => {
        const page = await show(RecordRow, { record: lost, sync: state() });
        expect(page.text()).toMatch(/House 7.*Not on the server any more/s);
        expect(page.text()).not.toMatch(/Approved/);
    });

    it('still says on its own page why the office looks at it', async () => {
        const page = await show(RecordPage, { record: 'r' }, state());
        expect(page.text()).toMatch(/Not on the server any more/);
        expect(page.text()).toMatch(/sent after this device had been disconnected/);
    });
});
