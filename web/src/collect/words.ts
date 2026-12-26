// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../strings/collect.en.json';
import { strings } from '@/lib/i18n/strings';

/** All wording of the collection app that is not about what goes wrong below the screens. */
export const t = strings<typeof en>('collect');
export type CollectKey = keyof typeof en;
