// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, watch } from 'vue';
import { locale } from '@/lib/i18n';

/** The page on screen, kept in the address after #. */
export const page = ref(decodeURI(location.hash.slice(1)) || 'components');
watch(page, (p) => (location.hash = p));
addEventListener('hashchange', () => (page.value = decodeURI(location.hash.slice(1)) || 'components'));

/** Sample text in both languages. Real wording lives in strings/. */
export const say = (en: string, bn: string) => (locale.value === 'bn' ? bn : en);
