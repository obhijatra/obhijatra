// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { WaitingOut } from '@/lib/api/types.gen';
import { formatBytes } from '@/lib/i18n';
import { t } from '../../words';

/** What to say about the server's disk, if it is getting full. The server tells only who can help it. */
export function diskWarning(items: readonly WaitingOut[]) {
    const item = items.find((x) => x.kind === 'disk_low' || x.kind === 'disk_full');
    if (!item) return undefined;
    const free = formatBytes(item.count);
    return item.kind === 'disk_full'
        ? { tone: 'error' as const, heading: t('disk_full'), text: t('disk_full_text', { free }) }
        : { tone: 'warning' as const, heading: t('disk_low'), text: t('disk_low_text', { free }) };
}
