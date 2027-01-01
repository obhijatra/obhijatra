// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type FunctionalComponent, h, inject, type VNodeChild } from 'vue';
import type { Text, TextNode, TextStyle } from '@/engine/types';
import { scheme } from '@/ui/theme/theme';
import { FILL } from '../context';

// The form's own words with their formatting. Everything is drawn from the pieces the engine layer gives, so
// no HTML from a form ever reaches the page.

function styleOf(style: TextStyle | null) {
    if (!style) return undefined;
    return {
        // Colours are chosen for a white page. On a dark one, or with high visibility, they would be hard to read.
        color: scheme.value === 'light' ? style.color : undefined,
        fontSize: style.fontSize,
        textAlign: style.align,
    };
}

function draw(node: TextNode): VNodeChild {
    if (node.kind === 'text') return node.text;
    if (node.kind === 'break') return h('br');
    const inside = node.children.map(draw);
    switch (node.kind) {
        case 'link':
            return h('a', { href: node.href, target: '_blank', rel: 'noopener noreferrer' }, inside);
        // Large letters, but not a heading: labels are often headings themselves.
        case 'heading':
            return h('span', { class: `fill-text-block fill-text-h${node.level}` }, inside);
        case 'strong':
            return h('strong', inside);
        case 'emphasis':
            return h('em', inside);
        case 'underline':
            return h('u', inside);
        case 'bullets':
            return h('ul', inside);
        case 'numbers':
            return h('ol', inside);
        case 'item':
            return h('li', inside);
        case 'span':
            return h('span', { style: styleOf(node.style) }, inside);
        default:
            return h('span', { class: 'fill-text-block', style: styleOf(node.style) }, inside);
    }
}

/** Marks the form's own words with their language. Plain text is ours, or what somebody has typed. */
export const FormText: FunctionalComponent<{ text: Text | string | null | undefined }> = ({ text }) =>
    typeof text === 'string'
        ? h('span', { class: 'fill-text', dir: 'auto' }, text)
        : h('span', { class: 'fill-text', ...inject(FILL, null)?.speech.value }, text?.nodes.map(draw));
FormText.props = ['text'];
