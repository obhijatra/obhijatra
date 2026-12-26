// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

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
    waiting: {
        list: (x, project) => ({
            id: x.id,
            title: l('waits_title', { n: x.count }),
            note: `${project.name} · ${x.name}`,
            to: `/projects/${project.id}/lists/${x.id}/decide`,
            icon: iconListAlt,
        }),
    },
});
