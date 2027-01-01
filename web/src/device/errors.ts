// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Everything that can go wrong below the screens. The website holds the wording for each code. */
export type DeviceErrorCode =
    // Opening the encrypted store
    | 'locked'
    | 'wrong_pin'
    | 'pin_wait'
    | 'pin_locked'
    | 'pin_too_short'
    | 'pin_too_simple'
    | 'offline_too_long'
    // Storage
    | 'storage_full'
    | 'storage_unavailable'
    | 'app_too_old'
    | 'damaged'
    | 'not_found'
    | 'wiped'
    // The same, but finished records of it are still sent
    | 'wiped_still_sent'
    | 'open_elsewhere'
    // Copies cannot be deleted while a form of theirs is open
    | 'copies_in_use'
    // Connection
    | 'no_connection'
    | 'server_error'
    | 'busy'
    | 'refused'
    // Joining a server
    | 'bad_link'
    | 'bad_code'
    | 'code_invalid'
    | 'too_many_attempts'
    | 'not_supported'
    | 'wrong_site'
    | 'not_compared'
    | 'key_in_use'
    | 'cannot_open'
    // The server refuses this device
    | 'bad_signature'
    | 'unknown_device'
    | 'device_revoked'
    | 'account_disabled'
    | 'nonce_expired'
    // The server's answers do not hold up
    | 'bad_page'
    | 'bad_receipt'
    | 'file_damaged'
    // Forms and records
    | 'form_not_ready'
    | 'form_closed'
    | 'keys_not_accepted'
    | 'update_needed'
    | 'edit_not_allowed'
    | 'record_too_large'
    | 'file_too_large'
    | 'too_many_files'
    | 'bad_file_name'
    | 'file_missing'
    | 'not_a_draft'
    | 'unsent_records'
    // A fault in this app
    | 'unexpected';

export interface ErrorFacts {
    /** Milliseconds until it makes sense to try again. */
    waitMs?: number;
    /** Tries left before the store locks. */
    triesLeft?: number;
    /** HTTP status, 0 when there was no answer. */
    status?: number;
    /** The server's own code for a refusal. */
    reason?: string;
}

export class DeviceError extends Error {
    constructor(
        readonly code: DeviceErrorCode,
        readonly facts: ErrorFacts = {},
        cause?: unknown,
    ) {
        super(code, cause === undefined ? undefined : { cause });
        this.name = 'DeviceError';
    }
}

export function isCode(e: unknown, ...codes: DeviceErrorCode[]): e is DeviceError {
    return e instanceof DeviceError && codes.includes(e.code);
}

/** Does something that nothing else depends on. Without room for it, it is left for the next time. */
export async function ifRoom(work: Promise<unknown>): Promise<void> {
    try {
        await work;
    } catch (e) {
        if (!isCode(e, 'storage_full')) throw e;
    }
}

/** The code to show for any error. */
export const codeOf = (e: unknown): DeviceErrorCode => (e instanceof DeviceError ? e.code : 'unexpected');
