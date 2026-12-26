// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Page, expect } from '@playwright/test';
import { type Collector, Village } from './collector';
import { inspect, LOOKS, words } from './looks';
import { OWNER, Someone, test } from './site';

// The lists, devices and messages of a project in several sizes, languages and colours; see looks.ts.

interface Town {
    /** A message to everyone, which one of them has. */
    note: string;
    owner: Someone;
    reader: Someone;
    /** Sees the devices and may not give them orders. */
    clerk: Someone;
    /** Looks after the people of one district and nobody else. */
    near: Someone;
    village: Village;
    /** Has two problems, and an order that waits. */
    rina: Collector;
    /** Was cut off with records on it. */
    shafiq: Collector;
    /** Two phones changed this row. */
    met: string;
    /** This one has a long history, and somebody has it. */
    old: string;
    /** This one was deleted. */
    gone: string;
}

/** WebKit, asked to scroll to the row and press at once, was seen to lose the press. */
const tickRahima = (page: Page) =>
    expect(() => page.getByRole('checkbox', { name: /Rahima/ }).check()).toPass();

const it = test.extend<object, { town: Town }>({
    town: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const village = await Village.found(owner, 'চরের খানা ২০২৭');
            const people: [head: string, village: string, members: string, phone: string][] = [
                ['Rahima Khatun', 'Uttar Char', '5', '01700-000001'],
                ['Jahid Hasan', 'Purba Para', '3', '01700-000002'],
                ['শাহনাজ বেগম', 'কালুয়ার চর', '৭', ''],
                ['Abdul Karim', 'Dakshin Para', '4', '01700-000004'],
                ['Mst. Momena Bewa Chowdhury', 'Notun Bazar beside the flood shelter', '2', ''],
            ];
            const rows: string[] = [];
            for (const [head, at, members, phone] of people)
                rows.push(await village.household(`${head}, ${at}`, { head, village: at, members, phone }));
            const [met = '', old = '', , gone = ''] = rows;
            const rina = await village.collector('Rina Das', 'Android 13; SM-A037F');
            const kamal = await village.collector('Kamal Uddin', 'Android 11; Nokia 5.3');
            const path = { list: village.list, row: old };
            await owner.call('POST /api/v1/lists/{list}/assign', {
                path,
                body: { rows: [old], owner: rina.person },
            });
            await rina.sync();
            await rina.visits(met, 'Rahima Khatun, Uttar Char', { members: '6', phone: '01700-000011' });
            await rina.visits(old, 'Jahid Hasan, Purba Para', { members: '4' });
            await rina.registers('Sohrab Ali, Purba Para', {
                head: 'Sohrab Ali',
                village: 'Purba Para',
                members: '8',
            });
            await kamal.visits(met, 'Rahima Khatun, Uttar Char', { members: '4' });
            await kamal.visits(gone, 'Abdul Karim, Dakshin Para', { members: '3' });
            await kamal.visits(crypto.randomUUID(), '', { village: 'Notun Bazar', members: '4' });
            await owner.call('DELETE /api/v1/lists/{list}/rows/{row}', { path: { ...path, row: gone } });
            await rina.sync();
            await kamal.sync();

            const day = 86_400_000;
            const [members, village2] = ['9', 'Uttar Char'];
            rina.clock(-9 * day);
            for (const head of ['Salma Akter', 'Nur Islam', 'Bimala Rani'])
                await rina.registers(`${head}, ${village2}`, { head, village: village2, members });
            rina.clock(0);
            rina.fill(90e6);
            await rina.reports();
            const shafiq = await village.collector('শফিকুল ইসলাম', 'Android 15; 2409BRN2CA');
            await shafiq.registers('Halima, Notun Bazar', { head: 'Halima', village: 'Notun Bazar' });
            await shafiq.reports();
            await owner.call('DELETE /api/v1/projects/{project}/devices/{device}', {
                path: { project: village.project, device: shafiq.phone },
            });
            await village.collector('Mst. Momena Bewa Chowdhury', 'Android 12; Infinix X6511B', 3 * day);
            for (const type of ['lock', 'resend'] as const)
                await owner.call('POST /api/v1/projects/{project}/devices/{device}/commands', {
                    path: { project: village.project, device: rina.phone },
                    body: { type },
                });
            const properties = { district: 'গাইবান্ধা' };
            for (const name of ['Parvin Sultana', 'Tapan Kumar Roy', 'জোবেদা খাতুন'])
                await owner.person(
                    { name, properties, roles: [{ role: 'collector', rows: { kind: 'all' } }] },
                    village.project,
                );
            const reader = await owner.colleague(
                { name: 'Nasrin Akter', roles: [{ role: 'analyst', rows: { kind: 'all' } }] },
                village.project,
            );
            const clerk = await owner.colleague(
                { name: 'Farhana Islam', roles: [{ role: 'data-manager', rows: { kind: 'all' } }] },
                village.project,
            );
            const some = { kind: 'match' as const, field: 'place/district', property: 'district' };
            const near = await owner.colleague(
                { name: 'Abdur Rahman', properties, roles: [{ role: 'supervisor', rows: some }] },
                village.project,
            );
            const write = (to: string, role: string, title: string, body: string) =>
                owner.call('POST /api/v1/projects/{project}/messages', {
                    path: { project: village.project },
                    body: {
                        to,
                        role,
                        people: to === 'people' ? [rina.person, shafiq.person] : [],
                        title,
                        body,
                    },
                });
            await write('people', '', '', 'Please come to the office on Sunday and bring the phone.');
            await write('role', 'data-manager', '', 'রবিবার সকাল ৯টায় ফুলছড়ি অফিসে সভা।');
            const { id: note } = await write(
                'everyone',
                '',
                'The ferry does not run on Tuesday',
                'Go to Notun Bazar by road instead.\n\nMeet at the school at 9. Whoever cannot come calls the office before Monday evening.',
            );
            // The first contact brings the message, the second tells that it has arrived.
            await kamal.sync();
            await kamal.sync();
            await use({ note, owner, reader, clerk, near, village, rina, shafiq, met, old, gone });
        },
        { scope: 'worker' },
    ],
});

interface Scene {
    who?: (t: Town) => Someone;
    at: (t: Town) => string;
    act?: (page: Page, say: (key: string) => string, t: Town) => Promise<void>;
    without?: string[];
}

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first();
const lists = (t: Town) => `/projects/${t.village.project}/lists`;
const list = (path: string) => (t: Town) => `${lists(t)}/${t.village.list}${path}`;
const devices = (t: Town) => `/projects/${t.village.project}/devices`;
const messages = (t: Town) => `/projects/${t.village.project}/messages`;
const choose = (page: Page, name: string, text: string) =>
    page.locator('input[type=file]').setInputFiles({ name, mimeType: 'text/csv', buffer: Buffer.from(text) });

const SCENES: Record<string, Scene> = {
    lists: { at: lists },
    'lists-new': { at: (t) => `${lists(t)}/new` },
    'lists-new-file': {
        at: (t) => `${lists(t)}/new`,
        act: async (page) => {
            await choose(
                page,
                'Tube wells in Gaibandha.csv',
                'Well,Union,Depth (feet),গ্রাম\nSchool well,Boali,120,উত্তর চর\nMosque well,Badiakhali,95,পূর্ব পাড়া\n',
            );
            await page.getByRole('checkbox').first().waitFor();
        },
    },
    'list-rows': { at: list('') },
    'list-rows-chosen': {
        at: list(''),
        act: tickRahima,
    },
    'list-rows-give': {
        at: list(''),
        act: async (page, say) => {
            await tickRahima(page);
            await button(page, say('assign')).click();
            await page.locator('dialog[open]').waitFor();
        },
    },
    'list-row-new': { at: list('/new') },
    'list-row': { at: (t) => list(`/rows/${t.old}`)(t) },
    'list-row-met': { at: (t) => list(`/rows/${t.met}`)(t) },
    'list-row-gone': { at: (t) => list(`/rows/${t.gone}`)(t) },
    'list-row-reader': { who: (t) => t.reader, at: (t) => list(`/rows/${t.old}`)(t) },
    'list-decide': { at: list('/decide') },
    'list-import': {
        at: list('/import'),
        act: async (page) => {
            await choose(
                page,
                'households.csv',
                'Name,head,village,members,Tube well\n' +
                    '"Rahima Khatun, Uttar Char",Rahima Khatun,Uttar Char,9,yes\n' +
                    '"Farida Yasmin, Notun Bazar",Farida Yasmin,Notun Bazar,3,no\n' +
                    ',Nobody,Uttar Char,1,no\n' +
                    '"Farida Yasmin, Notun Bazar",Farida Yasmin,Notun Bazar,4,no\n',
            );
            await page.locator('.ui-stats').waitFor();
        },
    },
    'list-rules': { at: list('/rules') },
    'list-rules-area': {
        at: list('/rules'),
        act: (page, say) => page.getByRole('radio', { name: say('access_match') }).check(),
    },
    devices: { at: devices },
    'device-reader': { who: (t) => t.clerk, at: (t) => `${devices(t)}/${t.rina.phone}` },
    'devices-site': { at: () => '/devices' },
    device: { at: (t) => `${devices(t)}/${t.rina.phone}` },
    'device-off': { at: (t) => `${devices(t)}/${t.shafiq.phone}` },
    'device-resend': {
        at: (t) => `${devices(t)}/${t.rina.phone}`,
        act: async (page, say) => {
            await button(page, say('resend')).click();
            await page.getByRole('radio', { name: say('resend_since') }).check();
        },
    },
    'device-disconnect': {
        at: (t) => `${devices(t)}/${t.rina.phone}`,
        act: (page, say) => button(page, say('disconnect')).click(),
    },
    'device-wipe': {
        at: (t) => `${devices(t)}/${t.rina.phone}`,
        act: (page, say) => button(page, say('wipe')).click(),
    },
    'devices-connect': {
        at: (t) => `${devices(t)}/connect`,
        act: (page, say) => button(page, say('connect_without')).click(),
    },
    'devices-sheet': {
        at: (t) => `${devices(t)}/connect`,
        act: async (page, say) => {
            await button(page, say('connect_without')).click();
            await page.locator('button[type=submit]').click();
            await page.locator('.c-cards').waitFor();
        },
    },
    messages: { at: messages },
    message: { at: (t) => `${messages(t)}/${t.note}` },
    'message-new': {
        at: (t) => `${messages(t)}/new`,
        act: async (page, say) => {
            await page.getByRole('radio', { name: say('who_people') }).check();
            for (const name of [/Rina Das/, /Tapan Kumar Roy/])
                await page.getByRole('checkbox', { name }).check();
        },
    },
    'message-new-role': {
        at: (t) => `${messages(t)}/new`,
        act: async (page, say) => {
            await page.getByRole('radio', { name: say('who_role') }).check();
            await page.locator('button[type=submit]').click();
        },
    },
    'message-new-near': {
        who: (t) => t.near,
        at: (t) => `${messages(t)}/new`,
        act: (page) => page.getByRole('checkbox', { name: /Tapan Kumar Roy/ }).check(),
    },
    'message-near': { who: (t) => t.near, at: (t) => `${messages(t)}/${t.note}` },
    'message-back': {
        at: (t) => `${messages(t)}/${t.note}`,
        act: (page, say) => button(page, say('take_back')).click(),
    },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(240_000);
        for (const look of LOOKS) {
            const area = name.split(/s?-|s$/)[0] + 's';
            const say = words(look.language ?? 'en', 'common', 'console', area);
            const page = await open(scene.who?.(town) ?? town.owner, scene.at(town), look);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, say, town);
            await page.waitForTimeout(200);
            await inspect(page, name, look, scene.without);
            await page.context().close();
        }
    });
}
