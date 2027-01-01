// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import './form.css';
import { createApp } from 'vue';
import { common, startStrings } from '@/lib/i18n';
import { errors, wordErrors } from '@/lib/i18n/errors';
import { startAppearance } from '@/ui/theme/theme';
import App from './App.vue';
import { patiently } from '@/lib/fetched';
import { start } from './state';
import { w, wordsOf } from './words';

// The page behind a link that lets people answer a form without an account: /f/#<token>.
startAppearance();
await patiently(() => startStrings([common, errors, w]));
wordErrors(wordsOf);
createApp(App).mount('#app');
void start();
