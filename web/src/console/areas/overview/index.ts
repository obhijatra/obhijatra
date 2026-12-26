// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconHome } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';

export default defineArea({
    strings: t,
    routes: [
        { path: '', meta: { title: () => t('overview') }, component: () => import('./OverviewPage.vue') },
    ],
    place: {
        to: '/',
        label: () => t('overview'),
        short: () => t('overview_short'),
        icon: iconHome,
        order: 10,
    },
});
