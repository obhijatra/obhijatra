// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import { call } from '@/lib/api/client';
import type { FormIn, FormOut } from '@/lib/api/types.gen';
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

/**
 * Saves part of what is set for a form. The rest is asked for first: somebody else may have changed
 * it since this page was opened, for example closed the form.
 */
export async function saveForm({ form, set }: FormContext, part: Partial<FormIn>): Promise<void> {
    const path = { form: form.id };
    const { name, status, access, settings } = await call('GET /api/v1/forms/{form}', { path });
    const body = { name, status, access, settings, ...part };
    set(await call('PUT /api/v1/forms/{form}', { path, body }));
}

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
