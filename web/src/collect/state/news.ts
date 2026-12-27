// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, watch } from 'vue';
import { engine } from './app';

/** Messages the person has not opened yet. */
export const unread = ref(0);

watch(
    engine,
    (now, _, onCleanup) => {
        unread.value = 0;
        if (!now) return;
        const { vault } = now;
        // Locked in the middle, or the store is being removed: nobody looks at the number then.
        const count = () =>
            void vault.library.unread().then(
                (all) => (unread.value = all.length),
                () => {},
            );
        count();
        onCleanup(vault.subscribe((topics) => topics.includes('messages') && count()));
    },
    { immediate: true },
);
