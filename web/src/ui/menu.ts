// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { IconShape } from './icons/shape';

/** One line of a Menu. */
export interface MenuItem {
    id: string;
    label: string;
    icon?: IconShape | undefined;
    /** A quieter word at the end of the line, such as the current value. */
    note?: string | undefined;
    danger?: boolean | undefined;
    disabled?: boolean | undefined;
    /** Makes it a line with a tick that turns on and off; the menu stays open. */
    checked?: boolean | undefined;
    /** Draws a line above this item, to set a group apart. */
    divider?: boolean | undefined;
    /** Goes to a page of the website. */
    to?: string | undefined;
}
