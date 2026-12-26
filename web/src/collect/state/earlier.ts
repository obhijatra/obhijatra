// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef, watch } from 'vue';
import type { Earlier } from '@/device';
import { device, engine } from './app';

/**
 * What the person who is working left in the store of an earlier enrolment, for example because they
 * needed a new code after losing their PIN. It moves only after they said that it is theirs.
 */
export const earlier = shallowRef<Earlier[]>([]);

export async function readEarlier(): Promise<void> {
    const person = engine.value?.vault.person;
    // A store that is being removed at this moment has nothing to offer.
    const found = person
        ? await device()
              .earlier(person)
              .catch(() => [])
        : [];
    if (engine.value?.vault.person === person) earlier.value = found;
}

watch(engine, readEarlier, { immediate: true });
