// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineArea } from '../../area';
import { t } from '../../words';
import { h, liveWords } from './words';

export default defineArea({
    strings: liveWords,
    tab: {
        path: 'live',
        label: () => t('live'),
        needs: 'live.results',
        order: 25,
        routes: [
            { path: '', component: () => import('./SessionsPage.vue') },
            {
                path: 'new',
                meta: { needs: 'live.host', whole: true, title: () => h('new') },
                component: () => import('./NewSession.vue'),
            },
            {
                path: ':session',
                meta: { whole: true, title: () => h('session') },
                component: () => import('./SessionFrame.vue'),
                children: [
                    { path: '', component: () => import('./SessionPage.vue') },
                    {
                        path: 'results',
                        meta: { title: () => h('results') },
                        component: () => import('./ResultsPage.vue'),
                    },
                    {
                        path: 'invite',
                        meta: { alone: true, title: () => h('invite') },
                        component: () => import('./InvitePage.vue'),
                    },
                    {
                        path: 'settings',
                        meta: { needs: 'live.host', title: () => t('project_settings') },
                        component: () => import('./SettingsPage.vue'),
                    },
                    {
                        path: 'add',
                        meta: { alone: true, needs: 'live.host', title: () => h('add') },
                        component: () => import('./KindPage.vue'),
                    },
                    {
                        path: 'add/:kind',
                        meta: { alone: true, needs: 'live.host', title: () => h('add') },
                        component: () => import('./EditPage.vue'),
                    },
                    {
                        path: 'polls/:poll',
                        meta: { alone: true, title: () => h('poll') },
                        component: () => import('./PollPage.vue'),
                    },
                    {
                        path: 'polls/:poll/edit',
                        meta: { alone: true, needs: 'live.host', title: () => h('edit') },
                        component: () => import('./EditPage.vue'),
                    },
                ],
            },
        ],
    },
});
