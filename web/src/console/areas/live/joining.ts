// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, type ComputedRef } from 'vue';
import { person } from '../../session';
import { useSession } from './session';

/** Where people join: the address as they type it, and the link with the code in it. */
export function useJoining(): { address: string; link: ComputedRef<string> } {
    const session = useSession();
    const page = `${person().site.url}/live/`;
    return {
        address: page.replace(/^https?:\/\//, ''),
        link: computed(() => `${page}#${encodeURIComponent(session.session.code)}`),
    };
}
