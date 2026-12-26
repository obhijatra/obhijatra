// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import './frame/console.css';
import { createApp } from 'vue';
import { watchRequests } from '@/lib/api/client';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { startAppearance } from '@/ui/theme/theme';
import { linkHost } from '@/ui/use/link';
import App from './App.vue';
import { around } from './requests';
import { router } from './router';
import { followSignOut } from './session';
import { showTitle } from './title';
import { watchVersion } from './version';
import { t } from './words';

startAppearance();
watchRequests(around);
await startStrings([common, errors, t]);
showTitle();
followSignOut();
watchVersion();

const app = createApp(App);
app.provide(linkHost, {
    href: (to) => router.resolve(to).href,
    // What goes wrong on the way is dealt with in router.ts.
    go: (to) => void router.push(to).catch(() => {}),
});
app.use(router);
app.mount('#app');
