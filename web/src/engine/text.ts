// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { MarkdownNode, TextChunk, TextRange, TextRole } from '@getodk/xforms-engine';
import type { Media, Text, TextNode, TextStyle } from './types';

type AnyRange = TextRange<TextRole>;

/** Anything markdown could mean something by. Text without it needs no reading, which is nearly all text. */
const MARKUP = /[*_`[\]<>#\\&\n\r]|^\s*[-+=]/;
/** The number in front of a question or of a line: `12) Age`. */
const NUMBERED = /^([ \t]*\d{1,9})([.)])(?=\s|$)/gm;
/** Stands behind such a number while markdown is read, which then sees no list. XML cannot hold this character. */
const HELD = '\u0001';
/** The engine reads markdown with this in the place of an answer, and leaves it there within HTML and code. */
const ANSWER = /`*--ODK-OUTPUT-STRING-(\d+)--`*/g;

const COLOUR = /^(?:#[0-9a-f]{3,8}|[a-z]{3,20}|(?:rgb|hsl)a?\([\d\s.,%/]{1,40}\))$/i;
const SIZE =
    /^(?:\d{1,3}(?:\.\d{1,3})?(?:px|pt|em|rem|%)|(?:x{1,2}-)?(?:small|large)|medium|smaller|larger)$/i;
const FAMILY = /^[\p{L}\p{N}\s,'"-]{1,100}$/u;
const LINK = /^(?:https?:\/\/|mailto:|tel:)/i;
const ENTITIES: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: '\u00A0' };

/** Only styles that cannot fetch anything or cover the page. */
function safeStyle(style: Partial<Record<string, string | undefined>> | undefined): TextStyle | null {
    if (!style) return null;
    const { color, 'font-family': family, 'font-size': size, 'text-align': align } = style;
    const safe: TextStyle = {
        ...(color && COLOUR.test(color) ? { color } : {}),
        ...(family && FAMILY.test(family) ? { fontFamily: family } : {}),
        ...(size && SIZE.test(size) ? { fontSize: size } : {}),
        ...(align === 'left' || align === 'center' || align === 'right' ? { align } : {}),
    };
    return Object.keys(safe).length > 0 ? safe : null;
}

/** Text without what was put in to read it, and with the answers, letter by letter as they were given. */
function asGiven(text: string, chunks: readonly TextChunk[]): string {
    return text.replaceAll(HELD, '').replace(ANSWER, (_, at: string) => chunks[Number(at)]?.asString ?? '');
}

/** HTML the forms standard does not list: its words stay, its tags go. */
function plainHtml(html: string, chunks: readonly TextChunk[]): TextNode[] {
    if (/^\s*<br\s*\/?>\s*$/i.test(html)) return [{ kind: 'break' }];
    const words = html
        .replace(/<!--[\s\S]*?(?:-->|$)/g, '')
        .replace(/<\/?[a-z][^>]*(?:>|$)/gi, '')
        .replace(/&(amp|lt|gt|quot|apos|nbsp);/g, (_, name: string) => ENTITIES[name] ?? '');
    const text = asGiven(words, chunks);
    return text.trim() === '' ? [] : [{ kind: 'text', text }];
}

/** `chunks` are what the text was put together from. */
function convert(nodes: readonly MarkdownNode[], chunks: readonly TextChunk[]): TextNode[] {
    return nodes.flatMap((node) => convertOne(node, chunks));
}

function convertOne(node: MarkdownNode, chunks: readonly TextChunk[]): TextNode[] {
    if (node.role === 'child') return [{ kind: 'text', text: asGiven(node.value, chunks) }];
    if (node.role === 'line-break') return [{ kind: 'break' }];
    if (node.role === 'html') return plainHtml(node.unsafeHtml, chunks);
    const children = convert(node.children, chunks);
    const { url, properties } = node as {
        url?: string;
        properties?: { style: Record<string, string | undefined> };
    };
    const style = safeStyle(properties?.style);
    switch (node.elementName) {
        case 'a':
            return LINK.test(url ?? '') ? [{ kind: 'link', href: url as string, children }] : children;
        case 'strong':
            return [{ kind: 'strong', children }];
        case 'em':
            return [{ kind: 'emphasis', children }];
        case 'u':
            return [{ kind: 'underline', children }];
        case 'ul':
            return [{ kind: 'bullets', children }];
        case 'ol':
            return [{ kind: 'numbers', children }];
        case 'li':
            return [{ kind: 'item', children }];
        case 'p':
            return [{ kind: 'paragraph', style, children }];
        case 'div':
            return [{ kind: 'block', style, children }];
        case 'span':
            return style ? [{ kind: 'span', style, children }] : children;
        default: {
            const level = Number(/^h([1-6])$/.exec(node.elementName)?.[1]);
            if (!level) return children;
            return [{ kind: 'heading', level: level as 1 | 2 | 3 | 4 | 5 | 6, children }];
        }
    }
}

const BLOCKS = new Set<TextNode['kind']>(['paragraph', 'block', 'heading', 'bullets', 'numbers', 'item']);

function plainOf(nodes: readonly TextNode[]): string {
    let out = '';
    for (const node of nodes) {
        if (node.kind === 'text') out += node.text;
        else if (node.kind === 'break') out += '\n';
        else {
            if (BLOCKS.has(node.kind) && out !== '' && !out.endsWith('\n')) out += '\n';
            out += plainOf(node.children);
        }
    }
    return out;
}

/** Text without formatting. */
export function plainText(words: string): Text {
    return { plain: words, nodes: words === '' ? [] : [{ kind: 'text', text: words }] };
}

class FormattedText implements Text {
    private parts: { plain: string; nodes: readonly TextNode[] } | null = null;

    constructor(
        private readonly read: () => readonly MarkdownNode[],
        private readonly chunks: readonly TextChunk[],
    ) {}

    private get content() {
        if (!this.parts) {
            const nodes = convert(this.read(), this.chunks);
            this.parts = { nodes, plain: plainOf(nodes) };
        }
        return this.parts;
    }

    get plain(): string {
        return this.content.plain;
    }

    get nodes(): readonly TextNode[] {
        return this.content.nodes;
    }
}

/** What the engine makes a text of. */
interface Chunked {
    readonly chunks: readonly TextChunk[];
    readonly guidanceChunks?: readonly TextChunk[];
}

const chunked = (range: AnyRange) => range as unknown as Chunked;

/**
 * The same words, with each number as the form has it. Markdown makes a list of lines with numbers, of which the
 * engine does not say where it begins, so all lists would be counted from 1.
 */
function numbered(range: AnyRange): AnyRange {
    const { chunks, guidanceChunks } = chunked(range);
    const held = ({ source, asString }: TextChunk) => ({
        source,
        asString: asString.replace(NUMBERED, `$1${HELD}$2`),
    });
    return Object.create(range, {
        chunks: { value: chunks.map(held) },
        guidanceChunks: { value: guidanceChunks?.map(held) },
    }) as AnyRange;
}

const known = new WeakMap<AnyRange, Text>();

/** The engine makes a new range whenever its words change, so what was read from one can be kept. */
export function textOf(range: AnyRange | null | undefined): Text | null {
    if (!range) return null;
    const before = known.get(range);
    if (before) return before;
    const words = range.asString;
    const text = MARKUP.test(words)
        ? new FormattedText(() => numbered(range).formatted, chunked(range).chunks)
        : plainText(words.trim());
    known.set(range, text);
    return text;
}

export function guidanceOf(range: AnyRange | null | undefined): Text | null {
    const nodes = range && numbered(range).guidance;
    if (!nodes || nodes.length === 0) return null;
    const text = new FormattedText(() => nodes, chunked(range).guidanceChunks ?? []);
    return text.plain === '' ? null : text;
}

export const NO_MEDIA: Media = Object.freeze({ image: null, bigImage: null, audio: null, video: null });

/** `jr://images/Tin%20roof.jpg` is the form's file "Tin roof.jpg". */
export function fileName(address: string): string {
    const path = address.replace(/^jr:\/\/[^/]*\//, '');
    try {
        return decodeURIComponent(path);
    } catch {
        return path;
    }
}

/** What `joinBigImages` in prepare.ts put between a picture and its larger one. */
const LARGER = /(?:%20)*#(?:%20)*(?=jr:\/\/)/;

export function mediaOf(range: AnyRange | null | undefined): Media {
    const image = range?.imageSource?.href;
    const audio = range?.audioSource?.href;
    const video = range?.videoSource?.href;
    if (!image && !audio && !video) return NO_MEDIA;
    const [small, large] = image?.split(LARGER) ?? [];
    return {
        image: small ? fileName(small) : null,
        bigImage: large ? fileName(large) : null,
        audio: audio ? fileName(audio) : null,
        video: video ? fileName(video) : null,
    };
}
