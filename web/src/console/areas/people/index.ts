// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconGroup } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { o } from '../programs/words';
import { p } from './words';

export default defineArea({
    strings: p,
    routes: [
        {
            path: 'people',
            meta: { needs: 'people.read' },
            children: [
                { path: '', meta: { title: () => t('people') }, component: () => import('./PeoplePage.vue') },
                {
                    path: 'new',
                    meta: { needs: 'people.manage', title: () => p('add') },
                    component: () => import('./NewPerson.vue'),
                },
                {
                    path: 'roles',
                    meta: { title: () => p('roles') },
                    component: () => import('./RolesPage.vue'),
                },
                {
                    path: 'roles/new',
                    meta: { needs: 'roles.manage', title: () => p('role_new') },
                    component: () => import('./RolePage.vue'),
                },
                {
                    path: 'roles/:role',
                    meta: { title: () => p('role') },
                    component: () => import('./RolePage.vue'),
                },
                {
                    path: ':person',
                    meta: { title: () => p('person'), strings: o },
                    component: () => import('./PersonPage.vue'),
                },
            ],
        },
    ],
    place: {
        to: '/people',
        label: () => t('people'),
        short: () => t('people_short'),
        icon: iconGroup,
        needs: 'people.read',
        order: 30,
    },
    tab: {
        path: 'team',
        label: () => t('team'),
        needs: 'team.read',
        order: 40,
        routes: [
            { path: '', component: () => import('./TeamPage.vue') },
            {
                path: 'new',
                meta: { needs: 'team.manage', whole: true, title: () => p('add') },
                component: () => import('./TeamNew.vue'),
            },
            {
                path: ':person',
                meta: { whole: true, title: () => p('person') },
                component: () => import('./TeamPerson.vue'),
            },
        ],
    },
});
