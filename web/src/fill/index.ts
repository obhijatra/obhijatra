// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineAsyncComponent } from 'vue';

/**
 * The screens for filling in a form, for the collection app, the public form and the preview in the console.
 * Nothing here is loaded before one of these is shown; see README.md.
 */

/** Opens a form and shows <FormFiller>, or <RecordView> for `mode: 'view'`. Takes the props of both. */
export const OpenForm = defineAsyncComponent(() => import('./OpenForm.vue'));
export { fetchParts } from './ahead';
export { openForm, openingProblem, type FormSource, type OpenedForm } from './open';
export type { TileSource } from './map/project';
export type { Correction } from './FormFiller.vue';
