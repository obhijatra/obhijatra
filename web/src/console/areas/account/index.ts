// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineArea } from '../../area';
import { t } from '../../words';
import { o } from '../programs/words';

// Reached from the account menu, not from the navigation.
export default defineArea({
    strings: t,
    routes: [
        {
            path: 'account',
            meta: { title: () => t('account') },
            children: [{ path: '', meta: { strings: o }, component: () => import('./AccountPage.vue') }],
        },
        {
            path: 'account/second-step',
            meta: { title: () => t('second_step_add') },
            component: () => import('./SecondStepPage.vue'),
        },
    ],
});
