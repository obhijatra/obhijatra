// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import type { ProjectOut } from '@/lib/api/types.gen';
import type { Need } from './area';

/** The project whose pages are on screen. */
export interface ProjectContext {
    readonly project: ProjectOut;
    /** Whether the signed-in person may do this in the project. */
    can(need: Need): boolean;
    /** Fetches the project again, for example after its number of forms has changed. */
    reload(): Promise<void>;
    /** Takes over what the server answered after a change. */
    set(project: ProjectOut): void;
    /** The address of a page in the project: at('team', person.id). */
    at(...parts: string[]): string;
    /** The pages above one that fills the whole screen (meta.whole), for <PageHeader :above>. */
    above(tab?: string): { label: string; to: string }[];
}

export const projectKey: InjectionKey<ProjectContext> = Symbol('project');

export function useProject(): ProjectContext {
    const context = inject(projectKey);
    if (!context) throw new Error('This page is not inside a project');
    return context;
}
