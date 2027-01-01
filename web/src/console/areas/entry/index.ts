// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineArea } from '../../area';
import { t } from '../../words';

// The pages before the console: setting up a new server, signing in, choosing a password.
export default defineArea({
    strings: t,
    routes: [
        {
            path: '/setup',
            name: 'setup',
            meta: { plain: true, open: true, title: () => t('setup') },
            component: () => import('./SetupPage.vue'),
        },
        {
            path: '/sign-in',
            name: 'sign-in',
            meta: { plain: true, open: true, title: () => t('sign_in_title') },
            component: () => import('./SignInPage.vue'),
        },
        {
            path: '/forgotten',
            name: 'forgotten',
            meta: { plain: true, open: true, title: () => t('forgot_link') },
            component: () => import('./ForgottenPage.vue'),
        },
        {
            path: '/welcome',
            name: 'welcome',
            meta: { plain: true, open: true, title: () => t('welcome') },
            component: () => import('./WelcomePage.vue'),
        },
        {
            path: '/second-step',
            name: 'second-step',
            meta: { plain: true, title: () => t('second_step') },
            component: () => import('./SecondStepPage.vue'),
        },
    ],
});
