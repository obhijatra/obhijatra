// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineArea } from '../../area';
import { k } from '../../parts/keys';
import { t } from '../../words';
import { b, builderWords } from '../builder/words';
import { l } from '../links/words';
import { draftWords, f, guideWords } from './words';

export default defineArea({
    strings: f,
    routes: [
        {
            path: 'keys',
            meta: { title: () => t('keys') },
            children: [{ path: '', meta: { strings: k }, component: () => import('./KeysPage.vue') }],
        },
    ],
    tab: {
        path: 'forms',
        label: () => t('forms'),
        needs: 'form.read',
        order: 10,
        routes: [
            { path: '', component: () => import('./FormsPage.vue') },
            {
                path: 'new',
                meta: { needs: 'form.edit', whole: true, title: () => f('add'), strings: draftWords },
                component: () => import('./NewForm.vue'),
            },
            {
                path: 'guide',
                meta: { whole: true, title: () => f('guide'), strings: guideWords },
                component: () => import('./GuidePage.vue'),
            },
            {
                path: ':form',
                meta: { whole: true, title: () => f('form') },
                component: () => import('./FormFrame.vue'),
                children: [
                    { path: '', component: () => import('./FormPage.vue') },
                    {
                        path: 'people',
                        meta: { needs: 'form.publish', title: () => f('people') },
                        component: () => import('./FormPeople.vue'),
                    },
                    {
                        path: 'encryption',
                        meta: { needs: 'form.publish', title: () => f('encryption'), strings: k },
                        component: () => import('./EncryptionPage.vue'),
                    },
                    {
                        path: 'links',
                        meta: { needs: 'links.manage', title: () => t('links'), strings: l },
                        component: () => import('../links/LinksPage.vue'),
                    },
                    {
                        path: 'links/new',
                        meta: { alone: true, needs: 'links.manage', title: () => t('links'), strings: l },
                        component: () => import('../links/NewLink.vue'),
                    },
                    {
                        path: 'links/:link',
                        meta: { alone: true, needs: 'links.manage', title: () => t('links'), strings: l },
                        component: () => import('../links/LinkPage.vue'),
                    },
                    {
                        path: 'links/:link/change',
                        meta: { alone: true, needs: 'links.manage', title: () => t('links'), strings: l },
                        component: () => import('../links/ChangeLink.vue'),
                    },
                    {
                        path: 'settings',
                        meta: { needs: ['form.publish', 'form.delete'], title: () => t('project_settings') },
                        component: () => import('./FormSettings.vue'),
                    },
                    {
                        path: 'draft',
                        meta: {
                            alone: true,
                            needs: 'form.edit',
                            title: () => f('draft'),
                            strings: draftWords,
                        },
                        component: () => import('./DraftPage.vue'),
                    },
                    {
                        path: 'build',
                        meta: {
                            alone: true,
                            needs: 'form.edit',
                            title: () => b('build'),
                            strings: builderWords,
                        },
                        component: () => import('../builder/BuilderPage.vue'),
                    },
                    {
                        path: 'versions/:version',
                        meta: { alone: true, title: () => f('version'), strings: draftWords },
                        component: () => import('./VersionPage.vue'),
                    },
                    {
                        path: 'versions/:version/try',
                        meta: { alone: true, title: () => f('try') },
                        component: () => import('./TryPage.vue'),
                    },
                ],
            },
        ],
    },
});
