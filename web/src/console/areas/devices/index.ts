// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import { iconDevices, iconSmartphone } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { d } from './words';

export default defineArea({
    strings: d,
    routes: [
        {
            path: 'devices',
            meta: { needs: 'people.manage' },
            children: [
                {
                    path: '',
                    meta: { title: () => t('devices') },
                    component: () => import('./DevicesPage.vue'),
                },
                {
                    path: 'connect',
                    meta: { title: () => d('connect') },
                    component: () => import('./ConnectPage.vue'),
                },
                {
                    path: ':device',
                    meta: { title: () => d('device') },
                    component: () => import('./DevicePage.vue'),
                },
            ],
        },
    ],
    place: {
        to: '/devices',
        label: () => t('devices'),
        short: () => t('devices'),
        icon: iconDevices,
        needs: 'people.manage',
        order: 40,
    },
    tab: {
        path: 'devices',
        label: () => t('devices'),
        needs: 'team.read',
        order: 50,
        routes: [
            { path: '', component: () => import('./DevicesPage.vue') },
            {
                path: 'connect',
                meta: { needs: 'devices.manage', whole: true, title: () => d('connect') },
                component: () => import('./ConnectPage.vue'),
            },
            {
                path: ':device',
                meta: { whole: true, title: () => d('device') },
                component: () => import('./DevicePage.vue'),
            },
        ],
    },
    waiting: async (project, signal) => {
        if (!project.can.includes('devices.manage')) return [];
        const { devices } = await call('GET /api/v1/projects/{project}/devices', {
            path: { project: project.id },
            query: { attention: true, status: 'active' },
            signal,
            background: true,
        });
        if (!devices.length) return [];
        await d.load();
        return [
            {
                id: `${project.id} devices`,
                title: d('waits_title', { n: devices.length }),
                note: project.name,
                to: `/projects/${project.id}/devices?attention=true`,
                icon: iconSmartphone,
            },
        ];
    },
});
