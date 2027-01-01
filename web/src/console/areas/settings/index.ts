// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconSettings } from '@/ui/icons/icons';
import { defineArea } from '../../area';
import { t } from '../../words';
import { h } from '../live/words';
import { p } from '../people/words';
import { o } from '../programs/words';

export default defineArea({
    // The choice about names in live sessions is given there in the same words.
    strings: {
        load: async () => {
            await Promise.all([p.load(), h.load()]);
        },
    },
    routes: [
        {
            path: 'settings',
            meta: { needs: 'site.manage', title: () => t('site_settings') },
            children: [{ path: '', meta: { strings: o }, component: () => import('./SettingsPage.vue') }],
        },
        {
            path: 'settings/mail',
            meta: { needs: 'site.manage', title: () => p('mail') },
            component: () => import('./MailPage.vue'),
        },
    ],
    place: {
        to: '/settings',
        label: () => t('site_settings'),
        icon: iconSettings,
        needs: 'site.manage',
        order: 90,
    },
});
