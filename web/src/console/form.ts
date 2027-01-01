// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { nextTick, onMounted, onScopeDispose, reactive, watch } from 'vue';
import { onBeforeRouteLeave, onBeforeRouteUpdate, type NavigationGuard } from 'vue-router';
import { Attempt } from '@/lib/api/attempt';
import { ApiError } from '@/lib/api/client';
import { errorText, fieldErrors } from '@/lib/i18n';
import { confirm } from '@/ui/dialogs';
import { t } from './words';

export interface Submit {
    readonly busy: boolean;
    /** What went wrong with the whole request; belongs in a Banner above the button. */
    readonly failure: string | undefined;
    /** No answer came, so what was asked for may have been done all the same. */
    readonly lost: boolean;
    /** What is wrong with single fields, by the name the server knows them by. */
    readonly errors: Readonly<Record<string, string | undefined>>;
    /** For <form novalidate @submit.prevent="form.submit">. True when the work was done. */
    submit(e?: Event): Promise<boolean>;
    clear(): void;
}

/**
 * Sending a form: check it here, send it, show what the server refuses beside the fields, and put the
 * keyboard where the first problem is.
 *
 * `known` lists the fields on screen, or tells whether one is there. A refusal of any other one is shown above
 * the button. `work` gets the attempt that this form stands for: hand it to the request, so that pressing
 * twice does nothing twice. A dialog that makes something takes the attempt from its page, see useAttempt.
 *
 * A form that makes something new opens another page, or closes, when it is done. It is `:inert="form.busy"`,
 * so that nobody goes on typing what would be lost then.
 */
export function useSubmit(
    known: readonly string[] | ((field: string) => boolean),
    work: (attempt: Attempt) => Promise<unknown>,
    check: () => Record<string, string | undefined> = () => ({}),
    attempt = new Attempt(),
): Submit {
    const state = reactive({
        busy: false,
        failure: undefined as string | undefined,
        lost: false,
        errors: {} as Record<string, string | undefined>,
        submit,
        clear() {
            state.failure = undefined;
            state.lost = false;
            state.errors = {};
        },
    });

    async function submit(e?: Event): Promise<boolean> {
        if (state.busy) return false;
        const form = e?.currentTarget as HTMLElement | undefined;
        const pressed = form?.ownerDocument.activeElement;
        state.clear();
        const wrong = Object.entries(check()).filter(([, text]) => text);
        if (wrong.length || unread(form)) {
            state.errors = Object.fromEntries(wrong);
            await toProblem(form, pressed);
            return false;
        }
        state.busy = true;
        try {
            await work(attempt);
            return true;
        } catch (error) {
            // 503 says for certain that nothing was done; see docs/api.md.
            state.lost =
                error instanceof ApiError &&
                (error.status === 0 || (error.status >= 500 && error.status !== 503));
            const refused = Object.entries(fieldErrors(error));
            const there = (field: string) =>
                typeof known === 'function' ? known(field) : known.includes(field);
            const shown = refused.filter(([field]) => there(field));
            state.errors = Object.fromEntries(shown);
            const others = refused.filter(([field]) => !there(field));
            // The person said no to the question for the password: that is no news to them.
            const declined = error instanceof ApiError && error.code === 'confirm_password';
            if (others.length) state.failure = others.map(([, text]) => text).join(' ');
            else if (!shown.length) state.failure = declined ? t('not_confirmed') : errorText(error);
        } finally {
            state.busy = false;
        }
        await toProblem(form, pressed);
        return false;
    }
    return state;
}

/**
 * An attempt that a page holds for a button on it, or for a dialog or a box that can be closed. Once `shown`
 * has been read again after a lost answer, the person sees whether the last try arrived, and what they press
 * then is about the thing as it is now. While the dialog is open they do not: what they wrote is still in it,
 * and so is the message that it did not work. When it closes after a lost answer, `read` reads the page again.
 */
export function useAttempt(
    shown: () => unknown,
    dialog?: { open: () => boolean; read: () => unknown },
): Attempt {
    const attempt = new Attempt();
    watch(shown, () => {
        if (attempt.unseen && !dialog?.open()) attempt.over();
    });
    if (dialog)
        watch(dialog.open, (open) => {
            if (!open && attempt.unseen) void dialog.read();
        });
    return attempt;
}

/** Whether a day stands there that nobody can read. Its field says so itself, and sent would be no day at all. */
const unread = (form?: HTMLElement): boolean =>
    [...(form?.querySelectorAll('input') ?? [])].some((x) => x.validity.customError);

/** To the first field that is wrong, or back to where the keyboard was if being inert has cost it its place. */
async function toProblem(form?: HTMLElement, pressed?: Element | null): Promise<void> {
    await nextTick();
    const CONTROL = ':is(input, select, textarea, button):not(:disabled)';
    // A field of several controls, such as a day with its time, is marked as a whole.
    const control = form?.querySelector<HTMLElement>(
        `.ui-field-wrong ${CONTROL}, ${CONTROL}[aria-invalid="true"], [aria-invalid="true"] ${CONTROL}`,
    );
    if (control) control.focus();
    else if (pressed && document.activeElement === document.body) (pressed as HTMLElement).focus();
}

/** A copy of what is in a form, to compare with later. */
export const snapshot = (value: unknown): string => JSON.stringify(value);

/**
 * Asks before the person leaves a page on which something has not been saved. `read` takes in first
 * what is still being typed, where that does not happen by itself.
 */
export function useUnsaved(dirty: () => boolean, read?: () => Promise<unknown>): void {
    const warn = (e: BeforeUnloadEvent) => {
        if (dirty()) e.preventDefault();
    };
    onMounted(() => addEventListener('beforeunload', warn));
    onScopeDispose(() => removeEventListener('beforeunload', warn));
    const may: NavigationGuard = async (to, from) => {
        if (to.path === from.path) return true;
        await read?.();
        if (!dirty()) return true;
        return confirm({
            title: t('unsaved'),
            text: t('unsaved_text'),
            confirm: t('unsaved_leave'),
            danger: true,
        });
    };
    onBeforeRouteLeave(may);
    // The same page about something else, for example another person.
    onBeforeRouteUpdate(may);
}
