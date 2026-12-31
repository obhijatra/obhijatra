// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import { createApp } from 'vue';
import { common, startStrings } from '@/lib/i18n';
import { startAppearance } from '@/ui/theme/theme';
import App from './App.vue';
import type { Office } from './server';
import { t } from './words';

startAppearance();
const [office] = await Promise.all([
    fetch('/office.json').then((r) => r.json() as Promise<Office>),
    startStrings([common, t]),
]);
document.title = `${t('title')} · ${common('product_name')}`;
createApp(App, { office }).mount('#app');
