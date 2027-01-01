// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import type { FormOut, HookMessage, HookNew, HookOut } from '@/lib/api/types.gen';
import type { IconShape } from '@/ui/icons/shape';
import {
    iconBlock,
    iconCheckCircle,
    iconError,
    iconPause,
    iconSchedule,
    iconWarning,
} from '@/ui/icons/icons';
import type { Tone } from '@/ui/states';
import { o } from './words';

// A webhook tells another program what happens to records (contracts/webhooks-v1.md).

export const EVENTS = ['received', 'changed', 'reviewed', 'deleted', 'restored'] as const;
type Kind = (typeof EVENTS)[number] | 'test';
/** What a message is about, in words: "record.received" and "test" are kinds. */
export const kindText = (kind: string) => o(`event_${kind.replace('record.', '') as Kind}`);

/** What the fields of a webhook hold. A header without a value keeps the one that it has. */
export interface HookDraft {
    name: string;
    url: string;
    form: string;
    events: string[];
    answers: string;
    fields: string[];
    headers: { name: string; value: string }[];
}
export const MOST_HEADERS = 5;

export const freshHook = (): HookDraft => ({
    name: '',
    url: '',
    form: '',
    events: ['record.received'],
    answers: 'none',
    fields: [],
    headers: [],
});

export const draftOf = (h: HookOut): HookDraft => ({
    name: h.name,
    url: h.url,
    form: h.form,
    events: h.events,
    answers: h.answers,
    fields: h.fields,
    headers: h.headers.map((name) => ({ name, value: '' })),
});

export const hookIn = ({ headers, url, ...rest }: HookDraft): HookNew => ({
    ...rest,
    url: url.trim(),
    headers: headers.map(({ name, value }) => ({ name: name.trim(), ...(value && { value }) })),
});

export const HOOK_FIELDS = ['name', 'url', 'form', 'events', 'answers', 'fields', 'headers'];

/** What is missing. `kept` are the headers whose value the server knows. */
export function hookProblems(d: HookDraft, kept: readonly string[] = []) {
    const knows = (name: string) => kept.some((k) => k.toLowerCase() === name.trim().toLowerCase());
    return {
        name: d.name.trim() ? undefined : o('hook_name_empty'),
        url: d.url.trim() ? undefined : o('hook_address_empty'),
        events: d.events.length ? undefined : o('hook_events_empty'),
        fields: d.answers === 'chosen' && !d.fields.length ? o('hook_fields_empty') : undefined,
        headers: d.headers.some((h) => !h.name.trim() || (!h.value && !knows(h.name)))
            ? o('hook_header_empty')
            : undefined,
    };
}

type State = 'active' | 'trouble' | 'refused' | 'paused' | 'stopped';
const LOOKS: Record<State, [Tone, IconShape]> = {
    active: ['success', iconCheckCircle],
    trouble: ['warning', iconWarning],
    refused: ['warning', iconWarning],
    paused: ['neutral', iconPause],
    stopped: ['error', iconBlock],
};
export function hookState(h: HookOut): State {
    if (h.status !== 'active') return h.status as State;
    if (h.failures) return 'trouble';
    return h.refused ? 'refused' : 'active';
}

/** The computer that a webhook leads to. One address that no browser understands must not hide all the others. */
export function hostOf(address: string): string {
    try {
        return new URL(address).host;
    } catch {
        return address;
    }
}

/** How a webhook is doing, for a StatusChip. */
export function hookLook(h: HookOut) {
    const state = hookState(h);
    const [tone, icon] = LOOKS[state];
    return { tone, icon, text: o(`hook_${state}`) };
}

const MESSAGES: Record<string, [Tone, IconShape, 'message_waiting' | 'message_done' | 'message_failed']> = {
    waiting: ['info', iconSchedule, 'message_waiting'],
    done: ['success', iconCheckCircle, 'message_done'],
    failed: ['error', iconError, 'message_failed'],
};
export function messageLook(m: HookMessage) {
    const [tone, icon, key] = MESSAGES[m.state] ?? MESSAGES['waiting']!;
    return { tone, icon, text: o(key) };
}

/** What the page with the fields needs to know: the forms, and whether answers may be sent. */
export const hookChoices = (project: string) => async (signal: AbortSignal) => {
    const path = { project };
    const [forms, hooks] = await Promise.all([
        call('GET /api/v1/projects/{project}/forms', { path, signal }).catch(() => [] as FormOut[]),
        call('GET /api/v1/projects/{project}/hooks', { path, signal }),
    ]);
    return { forms, hooks };
};
