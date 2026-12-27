// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref } from 'vue';
import { ApiError, type Asked, type Around } from '@/lib/api/client';
import { returns } from '@/lib/api/connection';
import { askPassword } from './password';
import { leave, me, refresh } from './session';

// Every request of the console passes through here, so that no page has to deal with a lost
// connection, an old session or a password that has to be entered again.

/** False from the first request that did not get through until the server answers again. */
export const connected = ref(true);

/** True while an answer that somebody waits for takes long. */
export const slow = ref(false);

/** Goes up when the server says that the rights with which a page was opened hold no longer. */
export const rightsChanged = ref(0);

const PATIENCE = 8_000;
const PROBE_EVERY = 4_000;

const late = new Set<symbol>();

/** Starts the clock for one request; call what it returns when the answer is there. */
function clock({ background, heavy }: Asked): () => void {
    if (background || heavy) return () => {};
    const id = Symbol();
    const timer = setTimeout(() => {
        late.add(id);
        slow.value = true;
    }, PATIENCE);
    return () => {
        clearTimeout(timer);
        late.delete(id);
        slow.value = late.size > 0;
    };
}

async function answers(): Promise<boolean> {
    try {
        // Something else may answer in the server's place, for example the page of a public Wi-Fi.
        const res = await fetch('/healthz', { cache: 'no-store' });
        return res.ok && (await res.text()).trim() === 'ok';
    } catch {
        return false;
    }
}

/** Finds out whether the server can be reached now. If not, that is shown until it can. */
export async function reachable(): Promise<boolean> {
    const yes = await answers();
    if (yes) reached();
    else lost();
    return yes;
}

let probing = false;

async function probe(): Promise<void> {
    if (probing) return;
    probing = true;
    while (!connected.value) {
        await new Promise((r) => setTimeout(r, PROBE_EVERY));
        if (await answers()) reached();
    }
    probing = false;
}

function reached(): void {
    if (connected.value) return;
    connected.value = true;
    returns.value++;
}

function lost(): void {
    connected.value = false;
    void probe();
}

export const around: Around = async (go, asked) => {
    const stop = clock(asked);
    try {
        const res = await go();
        reached();
        return res;
    } catch (e) {
        stop();
        if (!(e instanceof ApiError)) throw e;
        if (e.status === 0) lost();
        else reached();
        if (e.code === 'other_person') leave();
        if (!asked.background && (await settled(e))) return around(go, asked);
        throw e;
    } finally {
        stop();
    }
};

/** Whether the person has put right what the server objected to, so that it can be asked again. */
async function settled(e: ApiError): Promise<boolean> {
    switch (e.code) {
        case 'confirm_password':
            return askPassword('confirm');
        case 'sign_in':
            return me.value !== null && askPassword('session');
        case 'second_step_required':
            // The rule is new. The router sees it in `me` and goes to the page for it.
            await refresh();
            return false;
        case 'rights_changed':
            // The message asks for another try; until then the page offers only what holds now.
            await refresh().catch(() => undefined);
            rightsChanged.value++;
            return false;
    }
    return false;
}
