// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { d, type DataKey } from './words';

// Why the server put a record aside (contracts/osp-v1.md, section 7), and what a person can do.

const REASONS = [
    'access_lost',
    'bad_record',
    'unreadable',
    'manifest_mismatch',
    'unexpected_encryption',
    'not_encrypted',
    'device_revoked',
    'account_disabled',
    'form_deleted',
    'original_missing',
    'too_many_edits',
    'record_deleted',
    'edit_not_allowed',
    'file_missing',
    'same_instance',
] as const;
type Reason = (typeof REASONS)[number];

/** The server can learn new reasons before this page does. */
const known = (reason: string): Reason | 'other' =>
    (REASONS as readonly string[]).includes(reason) ? (reason as Reason) : 'other';

/** What is the matter with it. */
export const reasonText = (reason: string) => d(`why_${known(reason)}` satisfies DataKey);
/** What to look at before deciding. */
export const reasonHelp = (reason: string) => d(`do_${known(reason)}` satisfies DataKey);
