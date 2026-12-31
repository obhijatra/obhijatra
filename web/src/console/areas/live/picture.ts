// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive, ref, shallowRef, watch } from 'vue';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, send } from '@/lib/api/client';
import type { LiveMade } from '@/lib/api/types.gen';
import { errorText } from '@/lib/i18n';
import { useSession } from './session';

const LARGEST = 5 * 1024 * 1024;
export const PICTURES = 'image/png,image/jpeg,image/webp,image/gif';

/** How many pictures are on their way to the server. */
export const sending = ref(0);
/** The field of the last one that has not arrived, since all was quiet. */
export const failed = shallowRef<HTMLElement>();

/** Waits for the pictures that are on their way. False when one of them has not arrived. */
export async function picturesSent(): Promise<boolean> {
    if (!sending.value) return true;
    await new Promise<void>((resolve) => {
        const stop = watch(sending, (n) => {
            if (n) return;
            stop();
            resolve();
        });
    });
    return !failed.value;
}

/**
 * Puts a picture that somebody chooses into the session and its ID into `into`. It is made smaller here, and
 * what a photo says about the place where it was taken stays on this computer.
 */
export function usePicture(into: { value: string | undefined }, maxPixels: number) {
    const session = useSession();
    const state = reactive({
        busy: false,
        wrong: undefined as string | undefined,
        async chosen(e: Event) {
            const el = e.target as HTMLInputElement;
            const file = el.files?.[0];
            if (!file || state.busy) return;
            state.busy = true;
            if (!sending.value++) failed.value = undefined;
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
                failed.value = el;
            } finally {
                state.busy = false;
                sending.value--;
                // Choosing the same file again must count as a change.
                el.value = '';
            }
        },
    });
    return state;
}
