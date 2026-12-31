// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { WaitingOut } from '@/lib/api/types.gen';
import { formatBytes, formatDate, formatRelative } from '@/lib/i18n';
import { t } from '../../words';

export interface Warning {
    tone: 'error' | 'warning';
    heading: string;
    text: string;
    /** Where the person can do something about it. */
    to?: string;
}

/** What to say about the server itself, if something is wrong. The server tells only who can help it. */
export function serverWarnings(items: readonly WaitingOut[]): Warning[] {
    return items.flatMap(({ kind, count }): Warning[] => {
        switch (kind) {
            case 'disk_full':
                return [
                    {
                        tone: 'error',
                        heading: t(kind),
                        text: t('disk_full_text', { free: formatBytes(count) }),
                    },
                ];
            case 'disk_low':
                return [
                    {
                        tone: 'warning',
                        heading: t(kind),
                        text: t('disk_low_text', { free: formatBytes(count) }),
                    },
                ];
            case 'certificate':
                return [
                    {
                        tone: 'error',
                        heading: t(kind),
                        text: t('certificate_text', { when: formatDate(count) }),
                        to: '/server',
                    },
                ];
            case 'backup_none':
            case 'backup_old':
                return [
                    { tone: 'warning', heading: t(kind), text: t(`${kind}_text`), to: '/server/backups' },
                ];
            case 'backup_missing':
                return [
                    {
                        tone: 'error',
                        heading: t(kind),
                        text: t('backup_missing_text'),
                        to: '/server/backups',
                    },
                ];
            case 'backup_failed': {
                const text = count
                    ? t('backup_failed_text', { when: formatRelative(count) })
                    : t('backup_failed_never');
                return [{ tone: 'error', heading: t(kind), text, to: '/server/backups' }];
            }
        }
        return [];
    });
}
