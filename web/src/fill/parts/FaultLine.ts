// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type FunctionalComponent, h } from 'vue';
import { beforeFault, type Fault, useFill } from '../context';

// What is wrong, on one line of a list and without formatting. The question and the form's message are in the
// language of the form, our own sentence in ours: each piece runs its own way, so that its full stop stays at its
// end, and the pieces follow each other as the page runs.
export const FaultLine: FunctionalComponent<{ name?: string; fault: Fault }> = ({ name, fault }) => {
    const { speech, dir } = useFill();
    const theirs = (words: string) => h('span', speech.value, words);
    const ours = (words: string) => h('span', { dir: 'auto' }, words);
    const { text, more } = fault;
    return h('span', { dir }, [
        name ? [theirs(beforeFault(name)), ' '] : null,
        typeof text === 'string' ? ours(text) : theirs(text.plain),
        more ? [' ', ours(more)] : null,
    ]);
};
FaultLine.props = ['name', 'fault'];
