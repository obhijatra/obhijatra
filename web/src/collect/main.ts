// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import './app.css';
import { createApp } from 'vue';
import { DeviceError } from '@/device';
import { deviceErrorText, words } from '@/device/wording';
import { common, startStrings, wordErrors } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { startAppearance } from '@/ui/theme/theme';
import { linkHost } from '@/ui/use/link';
import App from './App.vue';
import { router } from './router';
import { app as state, start } from './state/app';
import { takeOffer } from './state/joining';
import { watchInstall } from './state/platform';
import { startUpdates } from './state/update';
import { t } from './words';

/** The service worker looks after /collect/ and what is below it, and not after /collect. */
function moveIn(): boolean {
    if (location.pathname !== '/collect') return true;
    location.replace(`/collect/${location.hash}`);
    return false;
}

if (moveIn()) {
    watchInstall();
    // Before the router reads the address: the code in it must not stay in the history.
    takeOffer();
    startAppearance();
    wordErrors((e) => (e instanceof DeviceError ? deviceErrorText(e) : null));
    await startStrings([common, errors, words, t]);
    const app = createApp(App);
    app.provide(linkHost, {
        href: (to) => router.resolve(to).href,
        go: (to) => void router.push(to).catch(() => {}),
    });
    app.mount('#app');
    // First, because a new version loads the page again.
    await startUpdates();
    await start();
    if (state.state === 'ready') {
        // Which page comes first depends on who uses this device.
        app.use(router);
        // Somebody opens a link in a tab that shows the app already: the browser does not load the page again.
        addEventListener('popstate', () => {
            if (takeOffer()) void router.push('/join/check');
        });
    }
}
