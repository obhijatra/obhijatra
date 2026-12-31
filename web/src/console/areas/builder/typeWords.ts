// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Family } from './model/types';
import { q } from './words';

// What people read for the types, looks and parameters of model/types.ts. What nobody knows is shown as it is written.

/** A word of XLSForm as a part of a key: "columns-2" is look_columns_2, "dateTime" type_datetime. */
const wording = (key: string, ...words: string[]): string | null => {
    const whole = [key, ...words.map((word) => word.toLowerCase().replace(/[^a-z0-9]+/g, '_'))].join('_');
    return q.has(whole) ? q(whole) : null;
};

export const typeName = (type: string): string => wording('type', type) ?? type;
/** One line about what the type is for; empty for a type that nobody knows. */
export const typeText = (type: string): string => wording('type', type, 'text') ?? '';
export const familyName = (family: Family): string => q(`family_${family}`);
export const lookName = (look: string): string => wording('look', look) ?? look;
export const parameterName = (parameter: string): string => wording('parameter', parameter) ?? parameter;
/** One of the values between which a parameter chooses. */
export const parameterValue = (parameter: string, value: string): string =>
    wording('parameter', parameter, value) ?? value;
