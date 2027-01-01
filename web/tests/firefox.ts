// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Firefox drops presses in the first tenth of a second of a new page, so that nobody presses on something that has
 * just taken the place of something else. Tests are quicker than people. Other browsers do not look at this.
 */
export const firefoxUserPrefs = {
    'dom.input_events.security.minNumTicks': 0,
    'dom.input_events.security.minTimeElapsedInMS': 0,
};
