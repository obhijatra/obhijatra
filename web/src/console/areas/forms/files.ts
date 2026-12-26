// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormDraftOut, NeededFile } from '@/lib/api/types.gen';
import type { IconShape } from '@/ui/icons/shape';
import { iconAudioFile, iconDescription, iconImage, iconTable, iconVideocam } from '@/ui/icons/icons';
import type { Attached } from './save';

// The files that go with a form: which it asks for, which are there, and which of the files somebody
// has chosen is meant for which place.

export interface Place {
    name: string;
    icon: IconShape;
    state: 'there' | 'list' | 'own' | 'missing' | 'unused';
    size?: number;
    /** The shared list whose rows are taken, or could be. */
    list?: string | undefined;
}

const KINDS: [RegExp, IconShape][] = [
    [/\.(png|jpe?g|gif|webp|svg|bmp)$/i, iconImage],
    [/\.(mp3|m4a|aac|wav|ogg|amr|opus|flac)$/i, iconAudioFile],
    [/\.(mp4|webm|3gp|mov|mkv)$/i, iconVideocam],
    [/\.(csv|xml|geojson)$/i, iconTable],
];

export const iconOf = (name: string): IconShape =>
    KINDS.find(([ending]) => ending.test(name))?.[1] ?? iconDescription;

/** Every file the form asks for or has, the missing ones first. */
export function placesOf({ draft, missing }: Pick<FormDraftOut, 'draft' | 'missing'>): Place[] {
    const have = new Map(draft.files.map((x) => [x.name, x]));
    const lacking = new Map<string, NeededFile>(missing.map((x) => [x.name, x]));
    const wanted = draft.schema?.files ?? [];
    const place = (name: string): Place => {
        const icon = iconOf(name);
        const need = lacking.get(name);
        if (need) return { name, icon, state: 'missing', list: need.list };
        const file = have.get(name);
        // The form fills this list itself, so publishing makes it.
        if (!file) return { name, icon, state: 'own' };
        if (!wanted.includes(name)) return { name, icon, state: 'unused', size: file.size ?? 0 };
        if (file.list) return { name, icon, state: 'list', list: file.list };
        return { name, icon, state: 'there', size: file.size ?? 0 };
    };
    const names = [...new Set([...wanted, ...have.keys(), ...lacking.keys()])];
    const rank = (p: Place) => ['missing', 'there', 'list', 'own', 'unused'].indexOf(p.state);
    return names.map(place).sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}

const plain = (name: string) =>
    name
        .normalize('NFC')
        .toLowerCase()
        .replace(/[\s_-]+/g, '_');

/**
 * Which place each chosen file is for. Names must be the same; capital letters, spaces and hyphens
 * are forgiven, because phones and mail programs change them.
 */
export function match(
    files: readonly File[],
    wanted: readonly string[],
): { fits: Attached[]; others: File[] } {
    const fits: Attached[] = [];
    const others: File[] = [];
    for (const file of files) {
        const name = wanted.includes(file.name)
            ? file.name
            : wanted.find((w) => plain(w) === plain(file.name));
        if (name) fits.push({ name, file });
        else others.push(file);
    }
    return { fits, others };
}

/** The files that an XForm names, before the server has read it. */
export const namedIn = (xform: string): string[] => [
    ...new Set(
        [...xform.matchAll(/jr:\/\/[\w-]+\/([^"'<]+)/g)].map((m) => m[1]!.trim().replace(/&amp;/g, '&')),
    ),
];

/** The files there are, with these put in or in place of others. */
export const merged = (old: readonly Attached[], fresh: readonly Attached[]): Attached[] => [
    ...old.filter((x) => !fresh.some((y) => y.name === x.name)),
    ...fresh,
];
