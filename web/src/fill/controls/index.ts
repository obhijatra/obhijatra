// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Component } from 'vue';
import type { QuestionType } from '@/engine/types';
import { lazily } from '@/lib/lazily';
import NumberControl from './NumberControl.vue';
import SelectControl from './SelectControl.vue';
import TextControl from './TextControl.vue';

// The most common controls come with the screens; the others when a form first needs them.
const WhenControl = lazily(() => import('./WhenControl.vue'));
const FileControl = lazily(() => import('./FileControl.vue'));
const TraceControl = lazily(() => import('./TraceControl.vue'));

export const CONTROLS: Record<QuestionType, Component> = {
    text: TextControl,
    integer: NumberControl,
    decimal: NumberControl,
    select_one: SelectControl,
    select_multiple: SelectControl,
    rank: lazily(() => import('./RankControl.vue')),
    range: lazily(() => import('./RangeControl.vue')),
    acknowledge: lazily(() => import('./ConfirmControl.vue')),
    date: WhenControl,
    time: WhenControl,
    datetime: WhenControl,
    geopoint: lazily(() => import('./PlaceControl.vue')),
    geotrace: TraceControl,
    geoshape: TraceControl,
    barcode: lazily(() => import('./CodeControl.vue')),
    image: lazily(() => import('./PictureControl.vue')),
    audio: FileControl,
    video: FileControl,
    file: FileControl,
};
