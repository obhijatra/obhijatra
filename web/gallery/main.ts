// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import { createApp } from 'vue';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { startAppearance } from '@/ui/theme/theme';
import { linkHost } from '@/ui/use/link';
import Gallery from './Gallery.vue';
import { page } from './page';

startAppearance();
await startStrings([common, errors]);
const app = createApp(Gallery);
app.provide(linkHost, {
    href: (to) => `#${to}`,
    go: (to) => (page.value = to),
});
app.mount('#app');
