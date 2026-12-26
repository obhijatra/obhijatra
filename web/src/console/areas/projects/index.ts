// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconFolder } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';

export default defineArea({
    strings: t,
    routes: [
        {
            path: 'projects',
            meta: { title: () => t('projects') },
            component: () => import('./ProjectsPage.vue'),
        },
    ],
    place: { to: '/projects', label: () => t('projects'), icon: iconFolder, order: 20 },
    tab: {
        path: 'settings',
        label: () => t('project_settings'),
        needs: 'project.manage',
        order: 70,
        routes: [{ path: '', component: () => import('./ProjectSettings.vue') }],
    },
});
