// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { areaOf, formatLength, lengthOf, open } from '@/fill/geo';
import { formatNumber } from '@/lib/i18n';
import type { Place } from './answers';
import { d } from './words';

const asPoint = ({ lat, lon }: Place) => ({ lat: Number(lat), lon: Number(lon), alt: null, acc: null });

/** How long a walked line is, or how large a field is. */
export function sizeOf(points: readonly Place[], closed: boolean): string {
    const all = points.map(asPoint);
    if (!closed) return d('line_length', { length: formatLength(lengthOf(all)) });
    const metres = areaOf(open(all));
    return metres < 10_000
        ? d('area_m2', { n: formatNumber(Math.round(metres)) })
        : d('area_ha', { n: formatNumber(metres / 10_000, { maximumFractionDigits: 2 }) });
}
