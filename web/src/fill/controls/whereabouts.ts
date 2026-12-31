// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, ref, shallowRef } from 'vue';
import type { FormSession, GeoPoint } from '@/engine/types';

const round = (n: number, decimals: number) => Number(n.toFixed(decimals));

const pointOf = ({ coords }: GeolocationPosition): GeoPoint => ({
    lat: round(coords.latitude, 7),
    lon: round(coords.longitude, 7),
    alt: coords.altitude === null ? null : round(coords.altitude, 1),
    acc: round(coords.accuracy, 1),
});

/** Where the person is, roughly and soon: for looking at a map, not for an answer. */
export function whereNow(): Promise<GeoPoint> {
    return new Promise((done, fail) => {
        if (!navigator.geolocation) return fail(new Error('no location'));
        navigator.geolocation.getCurrentPosition((at) => done(pointOf(at)), fail, {
            maximumAge: 60_000,
            timeout: 15_000,
        });
    });
}

/** Whether the person has already let this website know where they are, so that asking does not disturb. */
export async function mayAsk(): Promise<boolean> {
    try {
        return (await navigator.permissions.query({ name: 'geolocation' })).state === 'granted';
    } catch {
        return false;
    }
}

/** The last place in the answers so far: the next is probably not far from it. */
export function placeInAnswers(session: FormSession): GeoPoint | null {
    for (const { node } of [...session.outline].reverse()) {
        if (node.kind !== 'question') continue;
        if (node.type === 'geopoint' && node.value) return node.value;
        if ((node.type === 'geotrace' || node.type === 'geoshape') && node.value[0]) return node.value[0];
    }
    return null;
}

/**
 * Where the person is, while the control needs it. A phone's first fix is often from a mast hundreds of metres
 * away; better ones follow, so this goes on until it is told to stop.
 */
export function useWhereabouts(onFix: (at: GeoPoint) => void) {
    const state = ref<'idle' | 'waiting' | 'denied' | 'failed'>('idle');
    const fix = shallowRef<GeoPoint | null>(null);
    let watching: number | undefined;

    function stop() {
        if (watching !== undefined) navigator.geolocation.clearWatch(watching);
        watching = undefined;
        if (state.value === 'waiting') state.value = 'idle';
    }

    function start() {
        if (state.value === 'waiting') return;
        fix.value = null;
        // Browsers give the place only to pages with a secure connection.
        if (!navigator.geolocation || !globalThis.isSecureContext) {
            state.value = 'failed';
            return;
        }
        state.value = 'waiting';
        watching = navigator.geolocation.watchPosition(
            (at) => {
                fix.value = pointOf(at);
                onFix(fix.value);
            },
            (e) => {
                // One late fix is no reason to give up, nor is one that fails after others: the next may come.
                if (e.code === e.TIMEOUT || (fix.value && e.code !== e.PERMISSION_DENIED)) return;
                stop();
                state.value = e.code === e.PERMISSION_DENIED ? 'denied' : 'failed';
            },
            { enableHighAccuracy: true, maximumAge: 0, timeout: 30_000 },
        );
    }

    onBeforeUnmount(stop);
    return { state, fix, start, stop };
}
