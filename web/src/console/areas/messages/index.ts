// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconMail } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { p } from '../people/words';
import { m } from './words';

export default defineArea({
    strings: m,
    tab: {
        path: 'messages',
        label: () => t('messages'),
        needs: 'message.send',
        order: 60,
        // The names of roles come from the area about people.
        routes: [
            { path: '', meta: { strings: p }, component: () => import('./MessagesPage.vue') },
            {
                path: 'new',
                meta: { strings: p, whole: true, title: () => m('new') },
                component: () => import('./NewMessage.vue'),
            },
            {
                path: ':message',
                meta: { strings: p, whole: true, title: () => m('message') },
                component: () => import('./MessagePage.vue'),
            },
        ],
    },
    waiting: {
        message: (x, project) => ({
            id: x.id,
            title: m('waits_title', { n: x.count }),
            note: `${project.name} · ${x.name}`,
            to: `/projects/${project.id}/messages/${x.id}?waiting=true`,
            icon: iconMail,
        }),
    },
});
