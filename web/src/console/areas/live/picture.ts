// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive, type Ref } from 'vue';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, send } from '@/lib/api/client';
import type { LiveMade } from '@/lib/api/types.gen';
import { errorText } from '@/lib/i18n';
import { useSession } from './session';

const LARGEST = 5 * 1024 * 1024;
export const PICTURES = 'image/png,image/jpeg,image/webp,image/gif';

/**
 * Puts a picture that somebody chooses into the session and its ID into `into`. It is made smaller here, and
 * what a photo says about the place where it was taken stays on this computer.
 */
export function usePicture(into: Ref<string | undefined>, maxPixels: number) {
    const session = useSession();
    const state = reactive({
        busy: false,
        wrong: undefined as string | undefined,
        async chosen(e: Event) {
            const el = e.target as HTMLInputElement;
            const file = el.files?.[0];
            if (!file || state.busy) return;
            state.busy = true;
            state.wrong = undefined;
            try {
                const { picture } = await import('@/fill/pictures');
                const small = await picture(file, { maxPixels, keepPlace: false }).catch(() => {
                    throw new ApiError(415, 'live_picture_type');
                });
                if (small.size > LARGEST) throw new ApiError(413, 'too_large');
                const res = await send(
                    'POST',
                    `/api/v1/live/${session.id}/pictures`,
                    { body: small, headers: { 'Content-Type': small.type } },
                    { attempt: new Attempt() },
                );
                into.value = ((await res.json()) as LiveMade).id;
            } catch (e) {
                state.wrong = errorText(e);
            } finally {
                state.busy = false;
                // Choosing the same file again must count as a change.
                el.value = '';
            }
        },
    });
    return state;
}
