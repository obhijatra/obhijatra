// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Area, Place, ProjectTab } from './area';

// Every folder in areas/ is an area; nothing has to be registered.
const found = import.meta.glob<Area>('./areas/*/index.ts', { eager: true, import: 'default' });
export const areas: readonly Area[] = Object.values(found);

const inOrder = <T extends { order: number }>(all: (T | undefined)[]): T[] =>
    all.filter((x) => x !== undefined).sort((a, b) => a.order - b.order);

export const places: readonly Place[] = inOrder(areas.map((a) => a.place));
export const tabs: readonly ProjectTab[] = inOrder(areas.map((a) => a.tab));
