// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Text in the composed form of Unicode (NFC). য় can be one sign or two that look the same. */
export const composed = (text: string): string => text.normalize('NFC');

/** Text for a search, to which neither capitals nor the way a letter was typed matter. */
export const plain = (text: string): string => composed(text).toLocaleLowerCase();

/** Whether a text holds what somebody typed into a search. */
export const matches = (text: string, search: string): boolean => plain(text).includes(plain(search.trim()));
