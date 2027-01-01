// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { PublicLink } from '../public/link';
import { Desk } from './forms-kit';
import { inspect, LOOKS, words } from './looks';
import { OWNER, Someone, test } from './site';

// Every page of the links of a form in several sizes, languages and colours; see looks.ts.

interface Town {
    owner: Someone;
    /** The pages of the links of the form that has some, and of the one that has none. */
    at: string;
    none: string;
    /** By their kind. */
    links: Record<'open' | 'person' | 'ended', string>;
    /** A link to a form that asks for a number, a day and a moment. */
    visits: string;
}

const PEOPLE: readonly [name: string, union: string, depth: string][] = [
    ['Rahima Khatun', 'Haldia', '120'],
    ['Karim Uddin', 'Haldia', '85'],
    ['Jahanara Begum', 'Fulchhari', '60'],
    ['Abdul Mannan Sarker', 'Fulchhari', '240'],
    ['Shefali Rani Das', 'Udakhali', '95'],
];

const it = test.extend<object, { town: Town }>({
    town: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const desk = await Desk.open(owner, 'Water in Gaibandha');
            const { project } = desk;
            const list = await owner.call('POST /api/v1/projects/{project}/lists', {
                path: { project },
                body: {
                    name: 'owners',
                    title: 'Owners of wells',
                    properties: ['depth', 'union'],
                    settings: {
                        access: 'all',
                        property: '',
                        person_property: '',
                        approval: false,
                        conflicts: 'newest',
                    },
                },
            });
            for (const [label, union, depth] of PEOPLE)
                await owner.call('POST /api/v1/lists/{list}/rows', {
                    path: { list: list.id },
                    body: { label, data: { depth, union } },
                });
            const open = await PublicLink.make(
                owner,
                {
                    closes_at: Date.parse('2027-03-31T18:00:00+06:00'),
                    max_records: 500,
                    question: true,
                    intro: 'We ask about every tube well in the union, so that none is left out.',
                    thanks: 'The results will hang in the union office in March.',
                    follow: 'https://example.org/wells',
                },
                { desk },
            );
            const made = (name: string, some: Partial<typeof open.out.settings>) =>
                owner.call('POST /api/v1/forms/{form}/links', {
                    path: { form: open.form },
                    body: { name, settings: { ...open.out.settings, question: false, ...some } },
                });
            const person = await made('Visit in February', {
                mode: 'person',
                list: list.id,
                prefill: { owner: 'label', depth: 'depth' },
            });
            await owner.call('POST /api/v1/links/{link}/people', { path: { link: person.id } });
            const status = (link: string, to: string) =>
                owner.call('POST /api/v1/links/{link}/status', { path: { link }, body: { status: to } });
            const ended = await made('Letter to the schools', { mode: 'once' });
            await status(ended.id, 'revoked');
            await status((await made('Village meeting in Haldia', {})).id, 'paused');
            await made('Census week', { opens_at: Date.parse('2030-02-01T09:00:00+06:00'), closes_at: 0 });
            const visits = await PublicLink.make(
                owner,
                {},
                {
                    desk,
                    name: 'Visits to wells',
                    asks: [
                        { name: 'owner', label: 'Who owns the tube well?', bangla: 'নলকূপটি কার?' },
                        { name: 'wide', type: 'decimal', label: 'How wide is it?', bangla: 'কতটা চওড়া?' },
                        { name: 'made', type: 'date', label: 'Made on', bangla: 'কবে বসানো?' },
                        { name: 'seen', type: 'dateTime', label: 'Last seen', bangla: 'শেষ কবে দেখা?' },
                    ],
                },
            );
            const other = await desk.form('pump-repairs', { name: 'Pump repairs' });
            await use({
                owner,
                at: `/projects/${project}/forms/${open.form}/links`,
                none: `/projects/${project}/forms/${other.id}/links`,
                links: { open: open.out.id, person: person.id, ended: ended.id },
                visits: `/projects/${project}/forms/${visits.form}/links/${visits.out.id}`,
            });
        },
        { scope: 'worker' },
    ],
});

type Say = (key: string) => string;
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first();

const SCENES: Record<string, { at: (t: Town) => string; act?: (page: Page, say: Say) => Promise<void> }> = {
    links: { at: (t) => t.at },
    'links-none': { at: (t) => t.none },
    'link-new': { at: (t) => `${t.at}/new` },
    'link-new-mistakes': {
        at: (t) => `${t.at}/new`,
        act: async (page, say) => {
            await page.getByRole('radio').last().check();
            await button(page, say('make')).click();
            await page.locator('[aria-invalid=true]').first().waitFor();
        },
    },
    link: {
        at: (t) => `${t.at}/${t.links.open}`,
        act: async (page, say) => {
            await button(page, say('along_add')).click();
            await page.getByLabel(say('answer'), { exact: true }).fill('Rahima Khatun');
        },
    },
    'link-along': {
        at: (t) => t.visits,
        act: async (page, say) => {
            for (let i = 0; i < 4; i++) await button(page, say('along_add')).click();
            const box = (i: number) => page.getByLabel(say('answer'), { exact: true }).nth(i);
            await box(0).fill('রহিমা খাতুন '.repeat(40));
            await box(1).fill('wide');
            await box(2).fill('17/12/2026');
        },
    },
    'link-made': { at: (t) => `${t.at}/${t.links.open}?new` },
    'link-person': { at: (t) => `${t.at}/${t.links.person}` },
    'link-person-address': {
        at: (t) => `${t.at}/${t.links.person}`,
        act: async (page, say) => {
            await page.getByRole('button', { name: /Shefali/ }).click();
            await page.getByRole('menuitem', { name: say('person_address') }).click();
            await page.getByRole('dialog').waitFor();
        },
    },
    'link-ended': { at: (t) => `${t.at}/${t.links.ended}` },
    'link-end': {
        at: (t) => `${t.at}/${t.links.open}`,
        act: (page, say) => button(page, say('end')).click(),
    },
    'link-change': { at: (t) => `${t.at}/${t.links.person}/change` },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(120_000);
        for (const look of LOOKS) {
            const page = await open(town.owner, scene.at(town), look);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, words(look.language ?? 'en', 'common', 'console', 'links'));
            await page.waitForTimeout(200);
            await inspect(page, name, look);
            await page.context().close();
        }
    });
}
