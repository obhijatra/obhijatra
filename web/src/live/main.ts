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

// The page of a participant at /live/#<code>, the screen in the room at /live/screen/#<link>, results for others at
// /live/results/#<link>, and at /live/check/ the one for trying out the network of a room.
startAppearance();
const words = () => startStrings([common, errors, w]);
if (/^\/live\/screen(\/|$)/.test(location.pathname)) {
    const [Screen] = await Promise.all([fetched(() => import('./screen/Screen.vue')), patiently(words)]);
    createApp(Screen).mount('#app');
} else if (/^\/live\/results(\/|$)/.test(location.pathname)) {
    const { r } = await patiently(() => import('./shared/words'));
    const [Shared] = await Promise.all([
        fetched(() => import('./shared/Shared.vue')),
        patiently(() => startStrings([common, errors, w, r])),
    ]);
    createApp(Shared).mount('#app');
} else if (/^\/live\/check(\/|$)/.test(location.pathname)) {
    const { k } = await patiently(() => import('./check/words'));
    const [Check] = await Promise.all([
        fetched(() => import('./check/Check.vue')),
        patiently(() => startStrings([common, errors, k])),
    ]);
    createApp(Check).mount('#app');
} else {
    await patiently(words);
    start();
    createApp(App).mount('#app');
}
