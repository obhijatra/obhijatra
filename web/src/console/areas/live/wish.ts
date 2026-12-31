// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, onScopeDispose, reactive, ref, watch } from 'vue';

/** After this, what the server says counts again: another host may have chosen something else meanwhile. */
const PATIENCE = 5_000;

/**
 * A list to choose from whose choice is sent at once. Until the server has it, the list shows what was chosen: with the
 * arrow keys somebody goes through several, and an answer to the first must not take them back there.
 */
export function useWish(now: () => string, send: (value: string) => Promise<boolean>) {
    const wish = ref<string>();
    /** Goes up when it did not work, so that the list shows again how things are. */
    const tries = ref(0);
    let timer: ReturnType<typeof setTimeout> | undefined;
    const forget = () => {
        clearTimeout(timer);
        wish.value = undefined;
    };
    watch(now, (value) => value === wish.value && forget());
    onScopeDispose(() => clearTimeout(timer));
    return reactive({
        value: computed(() => wish.value ?? now()),
        tries,
        async choose(value: string) {
            clearTimeout(timer);
            wish.value = value;
            const done = await send(value);
            if (wish.value !== value) return; // something else was chosen since
            if (!done) tries.value++;
            if (!done || now() === value) forget();
            else timer = setTimeout(forget, PATIENCE);
        },
    });
}
