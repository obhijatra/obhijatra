// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref } from 'vue';

/**
 * Goes up each time the server answers again after it could not be reached. What failed to load in
 * the meantime tries again by itself (ui/use/async.ts and keyset.ts).
 */
export const returns = ref(0);
