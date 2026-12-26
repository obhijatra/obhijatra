// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../strings/fill.en.json';
import { strings } from '@/lib/i18n/strings';

/** All wording of the form screens. Load it (`t.load()`) before showing them; OpenForm does. */
export const t = strings<typeof en>('fill');
export type FillKey = keyof typeof en;
