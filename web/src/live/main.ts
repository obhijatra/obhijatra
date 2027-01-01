// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import './live.css';
import { createApp } from 'vue';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { w } from '@/polls/words';
import { startAppearance } from '@/ui/theme/theme';
import App from './App.vue';
import { fetched, patiently } from '@/lib/fetched';
import { start } from './state';

// The page of a participant at /live/#<code>, and the screen in the room at /live/screen/#<link>.
startAppearance();
const words = () => startStrings([common, errors, w]);
if (/^\/live\/screen(\/|$)/.test(location.pathname)) {
    const [Screen] = await Promise.all([fetched(() => import('./screen/Screen.vue')), patiently(words)]);
    createApp(Screen).mount('#app');
} else {
    await patiently(words);
    start();
    createApp(App).mount('#app');
}
