// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { IconShape } from './icons/shape';

/** One place in the main navigation. */
export interface NavItem {
    to: string;
    label: string;
    /** A shorter name for the bar at the foot of a phone, where "Live sessions" does not fit. */
    short?: string | undefined;
    icon: IconShape;
    current: boolean;
    /** Things there that wait for the person. */
    count?: number | undefined;
    /** What the number counts, for screen readers: "15 records to review". */
    countLabel?: string | undefined;
    /** Starts a new group under this heading. */
    group?: string | undefined;
}
