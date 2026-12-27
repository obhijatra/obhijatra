// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import {
    iconBlock,
    iconCheckCircle,
    iconCloudDone,
    iconCloudOff,
    iconDoneAll,
    iconFlag,
    iconSchedule,
    iconSmartphone,
    iconSync,
    iconWarning,
} from './icons/icons';
import type { IconShape } from './icons/shape';

export type Tone = 'neutral' | 'info' | 'success' | 'warning' | 'error';

// How each state of a record looks everywhere. The sync states are those of contracts/osp-v1.md as a
// person sees them, the review states those of the server.
export const STATES = {
    saved: ['neutral', iconSmartphone],
    offline: ['neutral', iconCloudOff],
    waiting: ['neutral', iconSchedule],
    sending: ['info', iconSync],
    sent: ['success', iconCloudDone],
    headoffice: ['success', iconDoneAll],
    attention: ['error', iconWarning],
    received: ['neutral', iconSchedule],
    has_issues: ['warning', iconFlag],
    approved: ['success', iconCheckCircle],
    rejected: ['error', iconBlock],
} as const satisfies Record<string, readonly [Tone, IconShape]>;

export type RecordState = keyof typeof STATES;
