// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

export interface Manifest {
    /** Fingerprint of what the bundle was made from. */
    inputs: string;
    /** The folder under web/public/tools/, such as converter-1a2b3c4d5e6f. */
    folder: string;
    /** The size of every file in bytes. */
    files: Record<string, number>;
}

export function buildConverter(options?: {
    force?: boolean;
    log?: (line: string) => void;
}): Promise<Manifest>;

export function readManifest(): Promise<Manifest | null>;
