// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LiveSettings } from '@/lib/api/types.gen';
import type { Option } from '@/ui/options';
import { h } from './words';

/** Without names, results are shown only from so many answers on, so that nobody can tell whose they are. */
export const NAMELESS_LEAST = 5;

/** What a new session starts with. The server chooses the code, and how many must have answered. */
export const emptySettings = (language: string): LiveSettings => ({
    name: '',
    place: '',
    code: '',
    passcode: '',
    names: 'off',
    min_shown: 0,
    language,
    theme: 'light',
    opens_at: 0,
    closes_at: 0,
    links: [],
    blocked: [],
    keep_days: 90,
});

export const NAMES = ['off', 'optional', 'asked', 'needed'] as const;

export const nameChoices = (): Option[] =>
    NAMES.map((n) => ({ value: n, label: h(`names_${n}`), hint: h(`names_${n}_hint`) }));
