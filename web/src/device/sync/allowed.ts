// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Connection } from '../stability/stability';

/** What a transfer carries. Small files are those up to 1 MiB. */
export type Cargo = 'data' | 'small_file' | 'large_file';

export const smallFile = 1 << 20;

export const cargoOf = (size: number): Cargo => (size <= smallFile ? 'small_file' : 'large_file');

/** True if something is left to go, and all of it is in large files. */
export const areLarge = (sizes: number[]): boolean =>
    sizes.length > 0 && sizes.every((size) => cargoOf(size) === 'large_file');

export interface Conditions {
    connection: Connection;
    /** The person pressed "Send now". */
    manual: boolean;
    /** The network is metered, and the administrator wants large files to wait for one that is not. */
    holdFiles: boolean;
}

/**
 * What may be sent or fetched now (contracts/stability-v1.md, "What may happen"). "trickle" means one
 * small piece now and then, which also measures the speed.
 */
export function allowed(cargo: Cargo, c: Conditions): 'yes' | 'trickle' | 'no' {
    if (cargo === 'large_file' && c.holdFiles) return 'no';
    if (c.manual || c.connection === 'good') return 'yes';
    if (c.connection !== 'fair') return 'no';
    return cargo === 'large_file' ? 'trickle' : 'yes';
}
