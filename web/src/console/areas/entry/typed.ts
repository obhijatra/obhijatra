// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref } from 'vue';

/**
 * The e-mail address that somebody typed to sign in, so that they need not type it again on the page for a
 * forgotten password. It is never part of an address of the website: those stand in logs.
 */
export const typed = ref('');
