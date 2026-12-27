// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type {
    RecordDetail,
    RecordDifference,
    RecordEvent,
    RecordKept,
    RecordRevision,
} from '@/lib/api/types.gen';
import type { Tone } from '@/ui/states';
import {
    iconArchive,
    iconBlock,
    iconChat,
    iconCheckCircle,
    iconDelete,
    iconEdit,
    iconInbox,
    iconListAlt,
    iconSmartphone,
    iconSync,
} from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import { DECISIONS } from './decisions';
import { type State, STATES } from './filters';
import type { Shape } from './shape';
import { d, type DataKey } from './words';

// What has happened to a record, in words, newest first.

export interface Step {
    readonly key: string;
    readonly icon: IconShape;
    readonly tone: Tone;
    readonly title: string;
    readonly who: string;
    readonly at: number;
    /** What somebody wrote about it. */
    readonly note: string;
    readonly differences: readonly RecordDifference[];
    /** Some differences are not listed. */
    readonly more: boolean;
    readonly kept: readonly RowKept[];
}

/** A row of a shared list that a version of the record has not changed, with what it would have changed. */
export type RowKept = Pick<RecordKept, 'list' | 'name' | 'row' | 'label'> & {
    readonly changes: readonly RecordKept[];
};

const REVIEWED: Record<State, readonly [Tone, DataKey]> = {
    approved: ['success', 'h_approved'],
    has_issues: ['warning', 'h_has_issues'],
    rejected: ['error', 'h_rejected'],
    received: ['neutral', 'h_reset'],
};

const SOURCES: Record<string, DataKey> = {
    device: 'h_from_device',
    web: 'h_from_web',
    public: 'h_from_public',
    openrosa: 'h_from_openrosa',
    import: 'h_from_import',
};

const KINDS: Record<string, readonly [IconShape, Tone, DataKey]> = {
    edited: [iconEdit, 'info', 'h_edited'],
    conflict: [iconSync, 'warning', 'h_conflict'],
    corrected: [iconEdit, 'info', 'h_corrected'],
    comment: [iconChat, 'neutral', 'h_comment'],
    settled: [iconCheckCircle, 'success', 'h_settled'],
    accepted: [iconInbox, 'success', 'h_accepted'],
    refused: [iconBlock, 'error', 'h_refused'],
    deleted: [iconDelete, 'neutral', 'h_deleted'],
    restored: [iconArchive, 'neutral', 'h_restored'],
    list_problems: [iconListAlt, 'warning', 'h_list_problems'],
};

const text = (data: Record<string, unknown>, name: string) =>
    typeof data[name] === 'string' ? data[name] : '';

function noteOf(event: RecordEvent, data: Record<string, unknown>): string {
    if (event.kind === 'comment') return text(data, 'text');
    if (event.kind === 'corrected') return text(data, 'reason');
    if (event.kind === 'list_problems' && Array.isArray(data['problems'])) {
        // Each is a code and the name of the list.
        const lists = data['problems'].map((p) => String(p).split(':').slice(1).join(':'));
        return [...new Set(lists)].filter(Boolean).join(', ');
    }
    return text(data, 'note');
}

function rowsOf(kept: readonly RecordKept[]): RowKept[] {
    const rows = new Map<string, RecordKept[]>();
    for (const k of kept) {
        const key = `${k.list} ${k.row}`;
        rows.set(key, [...(rows.get(key) ?? []), k]);
    }
    return [...rows.values()].map((changes) => ({ ...changes[0]!, changes }));
}

/** What the app notes down by itself, such as the end time, changes with every correction. */
const byApp = (shape: Shape, path: string) => path.startsWith('meta/') || !!shape.field(path)?.meta;

export function historyOf(record: Pick<RecordDetail, 'events' | 'revisions'>, shape: Shape): Step[] {
    const revisions = new Map(record.revisions.map((r): [number, RecordRevision] => [r.revision, r]));
    // What lists did not take over stands with the newest step about a version: once, and where a person has
    // chosen it.
    const told = new Set<RecordRevision>();
    return record.events.map((event, i) => {
        const data = (event.data ?? {}) as Record<string, unknown>;
        let [icon, tone, title] = KINDS[event.kind] ?? [iconInbox, 'neutral', 'h_other'];
        if (event.kind === 'received') {
            [icon, title] = [iconSmartphone, SOURCES[text(data, 'source')] ?? 'h_received'];
        } else if (event.kind === 'reviewed') {
            const state = text(data, 'state') as State;
            if (STATES.includes(state)) {
                icon = DECISIONS[state].icon;
                [tone, title] = REVIEWED[state];
            }
        }
        const made = ['edited', 'conflict', 'corrected'].includes(event.kind);
        const about = made || event.kind === 'settled' ? revisions.get(Number(data['rev'])) : undefined;
        const kept = about && !told.has(about) ? rowsOf(about.kept) : [];
        if (about) told.add(about);
        return {
            key: `${event.at} ${event.kind} ${i}`,
            icon,
            tone,
            title: d(title as 'h_other'),
            who: event.name,
            at: event.at,
            note: noteOf(event, data),
            differences: made ? (about?.differences.filter((c) => !byApp(shape, c.path)) ?? []) : [],
            more: made && !!about?.more,
            kept,
        };
    });
}
