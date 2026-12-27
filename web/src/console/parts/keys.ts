// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../../strings/keys.en.json';
import { errorText, strings } from '@/lib/i18n';
import { KeyError } from '../keyfile';

/** Wording about the keys of end-to-end encrypted forms. */
export const k = strings<typeof en>('keys');

export const keyProblem = (e: unknown): string => (e instanceof KeyError ? k(`key_${e.code}`) : errorText(e));
