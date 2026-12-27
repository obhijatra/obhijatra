// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { iconBlock, iconCheckCircle, iconFlag, iconUndo } from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import type { State } from './filters';
import type { DataKey } from './words';

export interface Decision {
    readonly icon: IconShape;
    /** What the button says. */
    readonly act: DataKey;
    /** What is said once one record has it. */
    readonly done: DataKey;
    /** The question before it, and what it means. */
    readonly ask: DataKey;
    readonly text: DataKey;
}

/** What a reviewer decides, by the state it gives a record. It looks the same in the table, on a record and in its history. */
export const DECISIONS: Record<State, Decision> = {
    approved: {
        icon: iconCheckCircle,
        act: 'approve',
        done: 'approved_one',
        ask: 'bulk_approve',
        text: 'bulk_approve_text',
    },
    has_issues: {
        icon: iconFlag,
        act: 'send_back',
        done: 'sent_back_one',
        ask: 'bulk_back',
        text: 'bulk_back_text',
    },
    rejected: {
        icon: iconBlock,
        act: 'reject',
        done: 'rejected_one',
        ask: 'bulk_reject',
        text: 'bulk_reject_text',
    },
    received: {
        icon: iconUndo,
        act: 'reset',
        done: 'reset_one',
        ask: 'bulk_reset',
        text: 'bulk_reset_text',
    },
};
