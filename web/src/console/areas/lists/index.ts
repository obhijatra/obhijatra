// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import { iconListAlt } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { l } from './words';

export default defineArea({
    strings: l,
    tab: {
        path: 'lists',
        label: () => t('lists'),
        needs: 'list.read',
        order: 30,
        routes: [
            { path: '', component: () => import('./ListsPage.vue') },
            {
                path: 'new',
                meta: { needs: 'list.manage', whole: true, title: () => l('new') },
                component: () => import('./NewList.vue'),
            },
            {
                path: ':list',
                meta: { whole: true, title: () => l('list') },
                component: () => import('./RowsPage.vue'),
            },
            {
                path: ':list/new',
                meta: { needs: 'list.edit', whole: true, title: () => l('row_new') },
                component: () => import('./NewRow.vue'),
            },
            {
                path: ':list/import',
                meta: { needs: 'list.edit', whole: true, title: () => l('import_title') },
                component: () => import('./ImportPage.vue'),
            },
            {
                path: ':list/decide',
                meta: { whole: true, title: () => l('list') },
                component: () => import('./DecidePage.vue'),
            },
            {
                path: ':list/rules',
                meta: { whole: true, title: () => l('list') },
                component: () => import('./RulesPage.vue'),
            },
            {
                path: ':list/rows/:row',
                meta: { whole: true, title: () => l('row') },
                component: () => import('./RowPage.vue'),
            },
        ],
    },
    waiting: async (project, signal) => {
        if (!project.can.includes('list.edit')) return [];
        const lists = await call('GET /api/v1/projects/{project}/lists', {
            path: { project: project.id },
            signal,
            background: true,
        });
        await l.load();
        return lists
            .map((x) => ({ list: x, n: (x.conflicts ?? 0) + (x.due ?? 0) }))
            .filter(({ n }) => n > 0)
            .map(({ list, n }) => ({
                id: list.id,
                title: l('waits_title', { n }),
                note: `${project.name} · ${list.title}`,
                to: `/projects/${project.id}/lists/${list.id}/decide`,
                icon: iconListAlt,
            }));
    },
});
