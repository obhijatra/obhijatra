// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconHistory } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { p } from '../people/words';

export default defineArea({
    strings: p,
    routes: [
        {
            path: 'audit',
            meta: { needs: 'audit.read', title: () => t('audit_log') },
            component: () => import('./AuditPage.vue'),
        },
    ],
    place: {
        to: '/audit',
        label: () => t('audit_log'),
        short: () => t('audit_short'),
        icon: iconHistory,
        needs: 'audit.read',
        order: 80,
    },
});
