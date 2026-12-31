// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../../../strings/data.en.json';
import { strings } from '@/lib/i18n';

export const d = strings<typeof en>('data');
export type DataKey = keyof typeof en;
