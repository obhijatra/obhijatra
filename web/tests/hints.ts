// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * What browsers write in their console about speed or about a test itself. Everything else that they
 * write there counts as a fault of a page. In order: WebKit and Chromium about a script that was fetched
 * ahead and not needed yet, or fetched again because the app that works without internet took over in
 * between; WebKit about a file of the converter that was still on its way when a test opened another
 * page; Firefox about its own driver, which looks at a page before all of it is there, about lists that
 * draw only the rows in view, and about pages that a test opens one after the other without a press.
 */
const HINTS = new RegExp(
    [
        'was preloaded using link preload but not used',
        'cross-world service worker resource mismatch',
        'tools/converter-\\w+/\\S+ due to access control checks',
        'Layout was forced before the page was fully loaded',
        'use a scroll-linked positioning effect',
        'has been classified as a bounce tracker',
    ].join('|'),
);

export const isHint = (text: string): boolean => HINTS.test(text);
