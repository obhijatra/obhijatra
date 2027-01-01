// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { inspect, LOOKS, words } from '../console/looks';
import { type Look, Someone } from '../console/site';
import { expect, PublicLink, saved, test } from './link';

// The page of a form by link in several sizes, languages and colours; see ../console/looks.ts.

const ASKS = [
    { name: 'owner', type: 'string', label: 'Who owns the tube well?', bangla: 'নলকূপটি কার?' },
    {
        name: 'state',
        type: 'string',
        label: 'Does it give water?',
        bangla: 'পানি ওঠে?',
        choices: [
            ['good', 'Yes, all year', 'হ্যাঁ, সারা বছর'],
            ['dry', 'Dry in spring', 'চৈত্রে শুকিয়ে যায়'],
        ] as const,
    },
];
const TEXTS = {
    en: {
        intro: 'We ask about every tube well in the four villages by the river.\n\nIt takes about three minutes. You may leave out what you do not know.',
        thanks: 'The list of all wells will hang in the union office from 15 February.',
    },
    bn: {
        intro: 'নদীর পাড়ের চার গ্রামের সব নলকূপের কথা জানতে চাই।\n\nমিনিট তিনেক লাগবে। যা জানেন না, বাদ দিতে পারেন।',
        thanks: 'সব নলকূপের তালিকা ১৫ ফেব্রুয়ারি থেকে ইউনিয়ন পরিষদে টাঙানো থাকবে।',
    },
};

const make = (who: Someone, look: Look, settings: object) =>
    PublicLink.make(
        who,
        {
            ...TEXTS[look.language!],
            follow: 'https://example.org/wells',
            closes_at: Date.now() + 9e8,
            ...settings,
        },
        { asks: ASKS, name: look.language === 'bn' ? 'নলকূপের তালিকা' : 'Tube wells by the river' },
    );

for (const look of LOOKS) {
    const title = `${look.size}, ${look.scheme}, ${look.language}, ${look.text ?? 100} %`;
    const w = words(look.language!, 'common', 'fill', 'public');
    const press = (page: Page, key: string) =>
        page
            .getByRole('button', { name: w(key), exact: true })
            .first()
            .click();
    const again = (link: PublicLink) => `${link.address}?lang=${look.language}`;

    test(`from the door to the thanks: ${title}`, async ({ office, open }) => {
        const link = await make(office, look, {});
        const page = await open(null, again(link), { ...look, routed: true });
        await page.getByRole('button', { name: w('start'), exact: true }).waitFor();
        await inspect(page, 'public-door', look);
        await press(page, 'start');
        await page.getByRole('textbox').fill('রহিমা খাতুন');
        await inspect(page, 'public-question', look);
        await press(page, 'next');
        await page.getByRole('radio').first().check();
        await press(page, 'next');
        await page.getByRole('button', { name: w('send'), exact: true }).waitFor();
        await inspect(page, 'public-end', look);

        // First without a connection to the server, and then it goes.
        await page.route('**/public/v1/records', (route) => route.abort());
        await press(page, 'send');
        await expect(page.getByText(w('state_waiting'))).toBeVisible();
        await inspect(page, 'public-not-sent', look);
        await press(page, 'another');
        await page.getByRole('textbox').fill('করিম উদ্দিন');
        await press(page, 'next');
        await saved(page, 'করিম উদ্দিন');
        await page.reload();
        await page.getByRole('heading', { name: w('drafts_title') }).waitFor();
        await inspect(page, 'public-waiting', look);
        await link.change({ closes_at: Date.now() - 1000 });
        await page.reload();
        await page.getByText(w('why_link_closed')).waitFor();
        await inspect(page, 'public-closed', look);
        await link.change({ closes_at: 0 });
        await page.reload();
        await page.getByRole('button', { name: w('start_new') }).waitFor();
        await press(page, 'draft_delete');
        await page.getByRole('alertdialog').waitFor();
        await inspect(page, 'public-delete', look);
        await page
            .getByRole('alertdialog')
            .getByRole('button', { name: w('draft_delete') })
            .click();
        await page.unroute('**/public/v1/records');
        await press(page, 'start');
        await page.getByRole('textbox').waitFor();
        await press(page, 'next');
        await press(page, 'next');
        await press(page, 'send');
        await expect(page.getByText(w('state_sent'))).toBeVisible();
        await inspect(page, 'public-thanks', look);
    });

    test(`a sum, and doors that stay closed: ${title}`, async ({ office, open }) => {
        const link = await make(office, look, { question: true, keep_drafts: false });
        const more = new URLSearchParams({ 'd[owner]': 'রহিমা খাতুন', 'd[visit/village]': '12' });
        const page = await open(null, `${again(link)}&${more}`, look);
        await page.getByRole('heading', { name: w('sum_title') }).waitFor();
        await page.getByRole('textbox').fill('1');
        await page.keyboard.press('Enter');
        await page.getByText(w('why_sum_wrong')).waitFor();
        await inspect(page, 'public-sum', look);
        await link.change({ question: false, opens_at: Date.now() + 9e7 });
        await page.reload();
        await page.getByText(w('why_link_early')).waitFor();
        await inspect(page, 'public-early', look);
        const once = await make(office, look, { mode: 'once' });
        await page.goto('/live/');
        await page.goto(again(once));
        await press(page, 'start');
        await page.getByRole('textbox').waitFor();
        await press(page, 'next');
        await press(page, 'next');
        await press(page, 'send');
        await expect(page.getByText(w('state_sent'))).toBeVisible();
        await page.reload();
        await page.getByRole('heading', { name: w('answered_title') }).waitFor();
        await inspect(page, 'public-answered', look);
        await page.goto('/live/');
        await page.goto('/f/');
        await page.getByRole('heading').first().waitFor();
        await inspect(page, 'public-none', look);
    });
}
