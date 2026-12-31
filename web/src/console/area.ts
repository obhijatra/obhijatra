// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What an area of the console is. README.md in this folder shows how to add one.

import type { RouteRecordRaw } from 'vue-router';
import type { Cap, ProjectOut, WaitingOut } from '@/lib/api/types.gen';
import type { IconShape } from '@/ui/icons/shape';

/** A right, or several of which any one is enough. */
export type Need = Cap | readonly Cap[];

/** Wording that must have arrived before a page is shown; what strings() returns. */
export interface Loadable {
    load(): Promise<void>;
}

/** A place in the main navigation. */
export interface Place {
    to: string;
    label: () => string;
    /** A shorter name for the bar at the foot of a phone. */
    short?: () => string;
    icon: IconShape;
    /** Who sees it: a right for the whole site. Left out, everybody does. */
    needs?: Need;
    /** Its position; the places that exist now are at 10, 20 and so on. */
    order: number;
}

/** A tab of every project. Its pages live at /projects/<project>/<path>. */
export interface ProjectTab {
    path: string;
    label: () => string;
    /** Who sees it: a right in that project. */
    needs: Need;
    order: number;
    /** Relative to the tab; the one with the empty path is the tab itself. */
    routes: RouteRecordRaw[];
}

/** Something in a project that waits for the signed-in person, shown on the overview. */
export interface Waiting {
    id: string;
    title: string;
    note?: string;
    to: string;
    icon: IconShape;
}

export interface Area {
    /** Loaded before any of the area's pages is shown. */
    strings: Loadable;
    /** Pages for the whole site. */
    routes?: RouteRecordRaw[];
    place?: Place;
    tab?: ProjectTab;
    /** How the kinds of waiting things that belong to this area look on the overview. */
    waiting?: Partial<Record<string, (item: WaitingOut, project: ProjectOut) => Waiting>>;
}

export const defineArea = (area: Area): Area => area;

/** Whether someone with these rights has what is needed. */
export function meets(can: readonly Cap[], need: Need | undefined): boolean {
    if (need === undefined) return true;
    return (typeof need === 'string' ? [need] : need).some((c) => can.includes(c));
}
