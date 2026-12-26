// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** One icon: its outline drawing and, if it has one, the filled drawing for "this is the chosen one". */
export interface IconShape {
    d: string;
    on?: string;
    /** Points along the reading direction, so it turns round in right-to-left languages. */
    mirror?: boolean;
}
