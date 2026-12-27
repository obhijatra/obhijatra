// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onBeforeUnmount, ref, watch } from 'vue';
import type { AnswerInput, Question, QuestionOf, QuestionType } from '@/engine/types';
import { digits, locale } from '@/lib/i18n/locale';
import { useFill } from '../context';
import type { Reading } from '../typed';

/** Names, descriptions and state for the element that takes the answer. */
export interface ControlAttrs {
    readonly 'aria-labelledby': string;
    readonly 'aria-describedby': string | undefined;
    readonly 'aria-invalid': 'true' | undefined;
    readonly 'aria-required': 'true' | undefined;
}

/** What every control is given. */
export interface ControlProps<T extends QuestionType> {
    readonly question: { [K in T]: QuestionOf<K> }[T];
    readonly attrs: ControlAttrs;
    /** The question has the screen to itself. */
    readonly alone: boolean;
}

/** A group of controls has no "required" or "invalid" of its own unless it is a group of radio buttons. */
export function groupAttrs(attrs: ControlAttrs) {
    return {
        role: 'group',
        'aria-labelledby': attrs['aria-labelledby'],
        'aria-describedby': attrs['aria-describedby'],
    };
}

/**
 * A field that is typed into. Nothing happens while someone types, because Bangla keyboards build a letter from
 * several keys; the text is read when the field is left or the page is.
 */
export function useTyped<T extends QuestionType>(
    question: () => QuestionOf<T>,
    read: (text: string) => Reading<AnswerInput<T>>,
    show: (value: NonNullable<QuestionOf<T>['value']>) => string,
) {
    const fill = useFill();
    const text = ref('');
    let typed = false;
    /** The answer the text on screen stands for, so that ৩৩ is not rewritten once it has been read. */
    let stands: unknown;

    function refresh() {
        const q = question();
        const unread = fill.unread.get(q.id);
        if (unread) text.value = unread.text;
        else text.value = q.value === null ? '' : show(q.value as NonNullable<typeof q.value>);
        stands = q.value;
    }

    function commit() {
        if (!typed) return;
        typed = false;
        const q = question();
        const reading = read(text.value);
        if ('wrong' in reading) fill.misread(q as unknown as Question, text.value, reading.wrong);
        else fill.give(q, reading.value as AnswerInput<T>);
        stands = question().value;
    }

    watch(
        () => question().value,
        (value) => {
            if (!typed && value !== stands && !fill.unread.has(question().id)) refresh();
        },
    );
    watch([() => question().id, locale, digits], () => !typed && refresh(), { immediate: true });
    watch(fill.cleared, (cleared) => {
        if (cleared?.question !== (question() as unknown as Question)) return;
        typed = false;
        refresh();
    });
    onBeforeUnmount(fill.beforeLeaving(commit));

    return {
        text,
        commit,
        /** For the field's `input` event. */
        typing(e: Event | string) {
            text.value = typeof e === 'string' ? e : (e.target as HTMLInputElement).value;
            typed = true;
        },
        /** For values that are pressed together rather than typed. */
        put(value: string) {
            text.value = value;
            typed = true;
            commit();
        },
        /** For the field's `blur` event. */
        leave: () => fill.afterPress(commit),
        refresh,
    };
}
