// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Component, defineAsyncComponent } from 'vue';
import type { QuestionType } from '@/engine/types';
import NumberControl from './NumberControl.vue';
import SelectControl from './SelectControl.vue';
import TextControl from './TextControl.vue';

// The most common controls come with the screens; the others when a form first needs them.
const WhenControl = defineAsyncComponent(() => import('./WhenControl.vue'));
const FileControl = defineAsyncComponent(() => import('./FileControl.vue'));
const TraceControl = defineAsyncComponent(() => import('./TraceControl.vue'));

export const CONTROLS: Record<QuestionType, Component> = {
    text: TextControl,
    integer: NumberControl,
    decimal: NumberControl,
    select_one: SelectControl,
    select_multiple: SelectControl,
    rank: defineAsyncComponent(() => import('./RankControl.vue')),
    range: defineAsyncComponent(() => import('./RangeControl.vue')),
    acknowledge: defineAsyncComponent(() => import('./ConfirmControl.vue')),
    date: WhenControl,
    time: WhenControl,
    datetime: WhenControl,
    geopoint: defineAsyncComponent(() => import('./PlaceControl.vue')),
    geotrace: TraceControl,
    geoshape: TraceControl,
    barcode: defineAsyncComponent(() => import('./CodeControl.vue')),
    image: defineAsyncComponent(() => import('./PictureControl.vue')),
    audio: FileControl,
    video: FileControl,
    file: FileControl,
};
