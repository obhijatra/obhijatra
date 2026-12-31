// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref } from 'vue';

/** The time, for "5 minutes ago"; it moves on every half minute. */
export const now = ref(Date.now());
setInterval(() => (now.value = Date.now()), 30_000);
document.addEventListener('visibilitychange', () => (now.value = Date.now()));
