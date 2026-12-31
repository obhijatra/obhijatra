// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../strings/live.en.json';
import { computed, ref } from 'vue';
import { locale } from '@/lib/i18n/locale';
import { strings } from '@/lib/i18n/strings';

/** What participants and the screen of a live session read, and hosts where they see the same. */
export const w = strings<typeof en>('live');

/** The language in which the hosts write. */
export const hostLanguage = ref('');
/** The same for `lang`, where the page speaks another one: a screen reader then changes its voice. */
export const theirs = computed(() =>
    hostLanguage.value && hostLanguage.value !== locale.value ? hostLanguage.value : undefined,
);
