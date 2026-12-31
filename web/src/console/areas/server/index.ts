// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconDns } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { s } from './words';

export default defineArea({
    strings: s,
    routes: [
        {
            path: 'server',
            children: [
                {
                    path: '',
                    meta: { needs: ['site.manage', 'backup.manage'], title: () => t('server') },
                    component: () => import('./ServerPage.vue'),
                },
                {
                    path: 'backups',
                    meta: { needs: 'backup.manage', title: () => s('backups') },
                    component: () => import('./BackupsPage.vue'),
                },
                {
                    path: 'backups/code',
                    meta: { needs: 'backup.manage', title: () => s('with') },
                    component: () => import('./BackupLockPage.vue'),
                },
                {
                    path: 'notice',
                    meta: { needs: 'site.manage', title: () => s('notice') },
                    component: () => import('./NoticePage.vue'),
                },
                {
                    path: 'licences',
                    meta: { title: () => s('licences') },
                    component: () => import('./LicencesPage.vue'),
                },
            ],
        },
    ],
    place: {
        to: '/server',
        label: () => t('server'),
        icon: iconDns,
        needs: ['site.manage', 'backup.manage'],
        order: 85,
    },
});
