// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** The colours a project can have; the server knows the same (httpapi/projects.go). */
export const COLOURS = ['teal', 'blue', 'violet', 'rose', 'amber', 'green', 'slate'] as const;

/** What the fields of a project hold while they are on screen. */
export interface ProjectDraft {
    name: string;
    description: string;
    colour: string;
}
