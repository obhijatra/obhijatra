// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AuditEntry } from '@/lib/api/types.gen';
import { p } from '../people/words';

/** What the log records, in the order in which the filter offers it. */
export const ACTIONS: readonly (readonly [group: string, actions: readonly string[]])[] = [
    ['session', ['login', 'login_failed', 'logout', 'ended', 'confirmed', 'confirm_failed']],
    [
        'account',
        [
            'created',
            'updated',
            'invite_link',
            'reset_link',
            'link_mailed',
            'link_not_mailed',
            'forgot_link',
            'password_set',
            'password_changed',
            'password_ended',
            'second_step_started',
            'second_step_on',
            'second_step_off',
            'recovery_code_used',
        ],
    ],
    ['role', ['given', 'taken', 'saved', 'deleted']],
    [
        'device',
        ['code_made', 'enrolled', 'revoked', 'command', 'command_done', 'command_failed', 'late_records'],
    ],
    ['survey_app', ['made', 'ended']],
    ['key', ['made', 'revoked']],
    ['hook', ['made', 'updated', 'secret', 'tested', 'again', 'paused', 'resumed', 'stopped', 'deleted']],
    ['project', ['created', 'updated']],
    [
        'form',
        [
            'created',
            'file_uploaded',
            'draft_saved',
            'draft_discarded',
            'published',
            'updated',
            'people',
            'encryption',
            'deleted',
        ],
    ],
    [
        'link',
        [
            'made',
            'updated',
            'paused',
            'resumed',
            'revoked',
            'people_added',
            'people_exported',
            'answer_again',
            'renewed',
        ],
    ],
    [
        'submission',
        [
            'received',
            'edited',
            'joined',
            'conflict',
            'corrected',
            'reviewed',
            'commented',
            'settled',
            'accepted',
            'refused',
            'exported',
            'deleted',
            'restored',
            'purged',
        ],
    ],
    [
        'list',
        [
            'created',
            'updated',
            'properties_added',
            'property_removed',
            'imported',
            'import_stopped',
            'exported',
            'deleted',
        ],
    ],
    [
        'row',
        ['created', 'updated', 'assigned', 'settled', 'deleted', 'restored', 'held_applied', 'held_dropped'],
    ],
    ['message', ['sent', 'deleted']],
    [
        'live',
        [
            'created',
            'changed',
            'copied',
            'interaction_added',
            'interaction_changed',
            'interaction_deleted',
            'picture_added',
            'ordered',
            'screen',
            'control',
            'items',
            'replied',
            'word',
            'cleared',
            'exported',
            'figures_saved',
            'share_made',
            'share_ended',
            'ended',
            'forgotten',
            'deleted',
        ],
    ],
    ['site', ['setup', 'settings', 'mail', 'mail_off', 'mail_trial', 'signing_key', 'updated', 'restored']],
    ['backup', ['asked', 'made', 'downloaded', 'removed', 'settings', 'code', 'locked']],
    ['audit', ['exported']],
];

type Key = Parameters<typeof p>[0];

/** What was done, in words. A newer server may record more than this page knows. */
export function actionName(action: string): string {
    const key = `act_${action.replace('.', '_')}` as Key;
    return p.has(key) ? p(key) : action;
}

export function kindName(kind: string): string {
    const key = `acts_${kind}` as Key;
    return p.has(key) ? p(key) : kind;
}

export function actorName(e: AuditEntry): string {
    if (e.actor_name) return e.actor_name;
    return e.actor_kind === 'system' || !e.actor_id ? p('actor_system') : e.actor_id;
}
