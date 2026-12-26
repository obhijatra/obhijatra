// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import { call } from '@/lib/api/client';
import type { FormIn, FormOut } from '@/lib/api/types.gen';
import { toLocalDigits } from '@/lib/i18n';
import type { IconShape } from '@/ui/icons/shape';
import { iconBlock, iconCheckCircle, iconEdit, iconPause } from '@/ui/icons/icons';
import type { Tone } from '@/ui/states';
import { f } from './words';

declare module 'vue-router' {
    interface RouteMeta {
        /** A page of a form with a heading of its own, without the form's name and parts above it. */
        alone?: boolean;
    }
}

/** The form whose pages are on screen; FormFrame provides it. */
export interface FormContext {
    readonly form: FormOut;
    /** Takes over what the server answered after a change. */
    set(form: FormOut): void;
    reload(): Promise<void>;
    /** The address of one of the form's pages: at('settings'). */
    at(...parts: string[]): string;
    /** The pages above one that has a heading of its own. */
    above(): { label: string; to: string }[];
}

export const formKey: InjectionKey<FormContext> = Symbol('form');

export function useForm(): FormContext {
    const context = inject(formKey);
    if (!context) throw new Error('This page is not about a form');
    return context;
}

/** Asks for the form as it is now, and shows that. */
export async function fetchForm({ form, set }: FormContext): Promise<FormOut> {
    const now = await call('GET /api/v1/forms/{form}', { path: { form: form.id } });
    set(now);
    return now;
}

/** Saves part of what is set for a form. The rest stays as `now` has it. */
export async function saveForm({ set }: FormContext, now: FormOut, part: Partial<FormIn>): Promise<FormOut> {
    const { id, name, status, access, settings, revision } = now;
    const saved = await call('PUT /api/v1/forms/{form}', {
        path: { form: id },
        body: { name, status, access, settings, revision, ...part },
    });
    set(saved);
    return saved;
}

/** A version as people read it, in their own digits. What goes to the server or into a file keeps the form's own. */
export const versionText = (version: string | undefined): string => toLocalDigits(version || '–');

export type FormStatus = 'draft' | 'open' | 'closing' | 'closed';

const LOOKS: Record<FormStatus, [Tone, IconShape]> = {
    draft: ['neutral', iconEdit],
    open: ['success', iconCheckCircle],
    closing: ['warning', iconPause],
    closed: ['neutral', iconBlock],
};

/** How a form stands, for a StatusChip: whether people can collect with it. */
export function statusLook(status: string) {
    const known = status as FormStatus;
    const [tone, icon] = LOOKS[known] ?? LOOKS.draft;
    return { tone, icon, text: f(`status_${known}`) };
}
