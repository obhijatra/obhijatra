// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, type ComputedRef } from 'vue';
import { toType } from '@/polls/room';
import { person } from '../../session';
import { useSession } from './session';

/**
 * Where people join: the address as they type it, and the link with the code in it. A server in an office without
 * internet also has a page that gives phones its certificate and then leads on to the session.
 */
export function useJoining(): { address: string; link: ComputedRef<string>; certificate: string } {
    const session = useSession();
    const { url, spelled, certificate_page: certificate } = person().site;
    const page = `${url}/live/`;
    return {
        address: toType(page, spelled),
        link: computed(() => `${page}#${encodeURIComponent(session.session.code)}`),
        certificate: certificate && `${certificate}/live/`,
    };
}
