// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive } from 'vue';
import { FormError } from '@/engine/errors';
import type { FormSession } from '@/engine/types';
import { type FormSource, openForm, openingProblem } from '@/fill';
import { failedRules } from '@/fill/tree';
import type { FormVersionOut } from '@/lib/api/types.gen';
import { formatList } from '@/lib/i18n';
import { f } from './words';

// Rules of a form that cannot be worked out. The server does not open forms, so what the engine finds
// here, before publishing and while somebody tries the form, is all that stops such a form.

/** The fingerprint of an XForm, or its text. */
type Which = Pick<FormVersionOut, 'xform'>;

/** For each XForm the names of the questions, with the engine's reason. A corrected form is another XForm. */
const found = shallowReactive(new Map<string, ReadonlyMap<string, string>>());

/** Remembers the rules that fail now, also when another answer hides the mistake again. */
export function noteFaults({ xform }: Which, session: FormSession): void {
    const known = found.get(xform);
    const fresh = failedRules(session).filter((rule) => !known?.has(rule.name));
    if (fresh.length === 0) return;
    found.set(xform, new Map([...(known ?? []), ...fresh.map((r) => [r.name, r.reason] as const)]));
}

export const faultsOf = ({ xform }: Which) =>
    Array.from(found.get(xform) ?? [], ([name, reason]) => ({ name, reason }));

/** Why a form does not open in a browser. */
export interface Refusal {
    readonly text: string;
    /** The Android app opens it all the same. */
    readonly appOnly: boolean;
}

/** What ODK has and no browser app does; see conformance/web-gaps.md. Other unknown functions work nowhere. */
const APP_ONLY = /^(?:depend|extract-signed|intersects|property)\(\)$|%W/;

function refusalOf(error: FormError): Refusal {
    const { code, params } = error;
    if (code === 'form_pattern') return { text: f('block_pattern', params), appOnly: false };
    if (code !== 'form_function_missing')
        return { text: f('block_opening', { reason: error.message }), appOnly: false };
    const others = String(params.functions)
        .split(', ')
        .filter((name) => !APP_ONLY.test(name));
    if (others.length === 0) return { text: openingProblem(error), appOnly: true };
    return { text: f('block_function', { functions: formatList(others) }), appOnly: false };
}

/** Opens a form as people will, to see whether it can be opened and which rules fail before any answer. */
export async function tryOpening(version: FormVersionOut, source: FormSource): Promise<Refusal | null> {
    try {
        // Nobody is here to say whether the form may ask for the place.
        const { session } = await openForm(source, { mode: 'preview', location: async () => null });
        noteFaults(version, session);
        session.close();
        return null;
    } catch (e) {
        if (e instanceof FormError) return refusalOf(e);
        throw e;
    }
}
