// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineArea } from '../../area';
import { keyWords, o } from './words';

// Phones with other survey apps stand among the devices, and the switches for all of this in the settings.
export default defineArea({
    strings: o,
    routes: [
        {
            path: 'account/keys/new',
            meta: { title: () => o('key_new') },
            children: [{ path: '', meta: { strings: keyWords }, component: () => import('./NewKey.vue') }],
        },
    ],
    tab: {
        path: 'hooks',
        label: () => o('hooks'),
        needs: 'hooks.manage',
        order: 65,
        routes: [
            { path: '', component: () => import('./HooksPage.vue') },
            {
                path: 'new',
                meta: { whole: true, title: () => o('hook_new') },
                component: () => import('./NewHook.vue'),
            },
            {
                path: ':hook',
                meta: { whole: true, title: () => o('hooks') },
                component: () => import('./HookPage.vue'),
            },
            {
                path: ':hook/change',
                meta: { whole: true, title: () => o('hook_change') },
                component: () => import('./ChangeHook.vue'),
            },
        ],
    },
});
