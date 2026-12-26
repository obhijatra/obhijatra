// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, ref, watch } from 'vue';
import type { SessionFile } from '@/engine/types';

/** The address of a file for `src`, given back to the browser when it is no longer shown. */
export function useBlobUrl(file: () => SessionFile | null | undefined) {
    const url = ref<string>();
    const drop = () => {
        if (url.value) URL.revokeObjectURL(url.value);
        url.value = undefined;
    };
    watch(
        file,
        async (now) => {
            drop();
            if (!now) return;
            const blob = await now.blob().catch(() => null);
            if (blob && file() === now) url.value = URL.createObjectURL(blob);
        },
        { immediate: true },
    );
    onBeforeUnmount(drop);
    return url;
}
