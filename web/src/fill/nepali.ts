// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The months of Nepal follow the sun and are announced year by year, so there is no rule, only this table. Its
// figures are those of the package bikram-sambat 1.8.1, written more briefly; see PROVENANCE.csv. The last years in
// it are forecasts.

/** How many days over 29 the twelve months have, for each kind of year. */
const KINDS =
    '223222101011 223231101011 232321110012 132321110102 223312101011 223321101011 222322011011 232321101011 222322101011 232321110102 232321110011 222322011002 132322011002 132322010102 223221110111 232312110111 132321110111 223222110111 123312110111'.split(
        ' ',
    );
/** Which kind each year is, from the first one on. */
const YEARS =
    'abcdaecdafcgafcgahciahjiakjaacdafcdafclafcgafcgahjiakjiacdabcdafcmafcgafcgahciakjiakjabcdafcnafclafcgahciakjiakjaaopqrsqq';
export const NEPALI_FIRST = 1970;
export const NEPALI_LAST = NEPALI_FIRST + YEARS.length - 1;

/** The days of each month of a year from the first to the last. */
export function nepaliLengths(year: number): number[] {
    const kind = KINDS[YEARS.charCodeAt(year - NEPALI_FIRST) - 97]!;
    return [...kind].map((over) => 29 + Number(over));
}
