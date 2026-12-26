// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import { iconMail } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { person } from '../../session';
import { t } from '../../words';
import { p } from '../people/words';
import { titleOf } from './message';
import { m } from './words';

const DAY = 86_400_000;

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
    // A message of one's own that somebody lacks after a day. After two weeks it is no news any more.
    waiting: async (project, signal) => {
        if (!project.can.includes('message.send')) return [];
        const { messages } = await call('GET /api/v1/projects/{project}/messages', {
            path: { project: project.id },
            signal,
            background: true,
        });
        await m.load();
        const now = Date.now();
        return messages
            .filter((x) => x.from === person().id && x.received < x.people)
            .filter((x) => x.at < now - DAY && x.at > now - 14 * DAY)
            .map((x) => ({
                id: x.id,
                title: m('waits_title', { n: x.people - x.received }),
                note: `${project.name} · ${titleOf(x)}`,
                to: `/projects/${project.id}/messages/${x.id}?waiting=true`,
                icon: iconMail,
            }));
    },
});
