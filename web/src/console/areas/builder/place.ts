// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import type { Position } from './model/questions';
import type { Spot } from './session';

// Going from one place of the builder to another. The page gives it to everything on it.

/** The parts of the page. `?part=` in its address names all but the first. */
export type Part = 'questions' | 'choices' | 'languages' | 'settings';

export interface Places {
    readonly part: Part;
    go(part: Part): void;
    /** Opens a question or group and puts the keyboard into its wording, or into the field for `key`. */
    open(id: number, key?: string, language?: string | null): void;
    /** Goes to what a problem is about. */
    show(spot: Spot): void;
    /** Asks for a type and adds a question there. Without a place it goes below the open one. */
    add(at?: Position): void;
}

export const placesKey: InjectionKey<Places> = Symbol('places');

/** Shown without the page around it, a component stays where it is. */
const NOWHERE: Places = { part: 'questions', go() {}, open() {}, show() {}, add() {} };

export const usePlaces = (): Places => inject(placesKey, NOWHERE);
