// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconBallot } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { d } from './words';

declare module 'vue-router' {
    interface RouteMeta {
        /** About a form's records, but with a heading of its own instead of the form's and its tabs. */
        alone?: boolean;
    }
}

const READ = 'submission.read';

export default defineArea({
    strings: d,
    tab: {
        path: 'data',
        label: () => t('data'),
        needs: [READ, 'submission.summary'],
        order: 20,
        routes: [
            { path: '', component: () => import('./FormsPage.vue') },
            { path: 'record/:record', meta: { needs: READ }, component: () => import('./ToRecord.vue') },
            {
                path: ':form',
                meta: { whole: true },
                component: () => import('./FormFrame.vue'),
                children: [
                    // Whoever may see totals only is led on to the charts by the frame.
                    { path: '', component: () => import('./RecordsPage.vue') },
                    {
                        path: 'charts',
                        meta: { title: () => d('charts') },
                        component: () => import('./ChartsPage.vue'),
                    },
                    {
                        path: 'map',
                        meta: { needs: READ, title: () => d('map') },
                        component: () => import('./MapPage.vue'),
                    },
                    {
                        path: 'checks',
                        meta: { needs: READ, title: () => d('checks') },
                        component: () => import('./ChecksPage.vue'),
                    },
                    {
                        path: 'aside',
                        meta: { needs: READ, title: () => d('aside') },
                        component: () => import('./AsidePage.vue'),
                    },
                    {
                        path: 'bin',
                        meta: { needs: 'submission.delete', title: () => d('bin') },
                        component: () => import('./BinPage.vue'),
                    },
                    {
                        path: 'export',
                        meta: { needs: 'submission.export', alone: true, title: () => d('export') },
                        component: () => import('./ExportPage.vue'),
                    },
                    {
                        path: ':record',
                        meta: { needs: READ, alone: true, title: () => d('record') },
                        component: () => import('./RecordPage.vue'),
                    },
                    {
                        path: ':record/correct',
                        meta: { needs: 'submission.edit', alone: true, title: () => d('correct') },
                        component: () => import('./CorrectPage.vue'),
                    },
                    {
                        path: ':record/compare',
                        meta: { needs: READ, alone: true, title: () => d('compare') },
                        component: () => import('./ComparePage.vue'),
                    },
                    {
                        path: ':record/twin',
                        meta: { needs: READ, alone: true, title: () => d('twin') },
                        component: () => import('./TwinPage.vue'),
                    },
                ],
            },
        ],
    },
    waiting: {
        aside: (x, project) => ({
            id: `${x.id} aside`,
            title: d('waits_aside', { n: x.count }),
            note: `${project.name} · ${x.name}`,
            to: `/projects/${project.id}/data/${x.id}/aside`,
            icon: iconBallot,
        }),
        conflicts: (x, project) => ({
            id: `${x.id} conflicts`,
            title: d('waits_conflicts', { n: x.count }),
            note: `${project.name} · ${x.name}`,
            to: `/projects/${project.id}/data/${x.id}?where=@conflict~filled`,
            icon: iconBallot,
        }),
    },
});
