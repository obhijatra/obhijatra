// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What the keys do in the builder. Everything here can also be done with buttons.

/** On a line of the outline. */
export type Command =
    | 'next'
    | 'previous'
    | 'first'
    | 'last'
    | 'unfold'
    | 'fold'
    | 'open'
    | 'choose'
    | 'choose-next'
    | 'choose-previous'
    | 'choose-all'
    | 'leave'
    | 'up'
    | 'down'
    | 'in'
    | 'out'
    | 'duplicate'
    | 'remove'
    | 'menu';
/** Anywhere on the page. */
export type PageCommand = 'undo' | 'redo' | 'add';

type Key = Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey'>;

export const APPLE = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform ?? '');

/** The Latin letter on a key, also while somebody writes Bangla with it. */
const letterOf = ({ key, code }: Key): string =>
    /^[a-z]$/i.test(key) ? key.toLowerCase() : (/^Key([A-Z])$/.exec(code)?.[1]?.toLowerCase() ?? '');

const PLAIN: Record<string, Command> = {
    ArrowDown: 'next',
    ArrowUp: 'previous',
    ArrowRight: 'unfold',
    ArrowLeft: 'fold',
    Home: 'first',
    End: 'last',
    Enter: 'open',
    ' ': 'choose',
    Escape: 'leave',
    Delete: 'remove',
    ContextMenu: 'menu',
};
const SHIFT: Record<string, Command> = {
    ArrowDown: 'choose-next',
    ArrowUp: 'choose-previous',
    ' ': 'choose',
    F10: 'menu',
};
const ALT: Record<string, Command> = { ArrowUp: 'up', ArrowDown: 'down', ArrowRight: 'in', ArrowLeft: 'out' };
const COMMAND: Record<string, Command> = { a: 'choose-all', d: 'duplicate' };

/** What a key means on a line of the outline. Copying, cutting and pasting are events of their own. */
export function commandOf(e: Key, apple = APPLE): Command | null {
    const command = apple ? e.metaKey : e.ctrlKey;
    if (command) return e.shiftKey || e.altKey ? null : (COMMAND[letterOf(e)] ?? null);
    if (e.metaKey || e.ctrlKey) return null;
    if (e.altKey) return e.shiftKey ? null : (ALT[e.key] ?? null);
    // The key "delete" of a Mac. On other computers keyboards for Bangla send it too, to take back a letter.
    if (e.key === 'Backspace') return apple && !e.shiftKey ? 'remove' : null;
    return (e.shiftKey ? SHIFT : PLAIN)[e.key] ?? null;
}

export function pageCommandOf(e: Key, apple = APPLE): PageCommand | null {
    if (e.altKey || !(apple ? e.metaKey : e.ctrlKey)) return null;
    if (e.key === 'Enter') return 'add';
    const letter = letterOf(e);
    if (letter === 'z') return e.shiftKey ? 'redo' : 'undo';
    return letter === 'y' && !apple ? 'redo' : null;
}

/** Whether a key writes something, for finding a line by how it begins. */
export const isLetter = (e: Key): boolean =>
    e.key.trim() !== '' && [...e.key].length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey;

const [CTRL, ALTER, SHIFTS] = APPLE ? ['⌘', '⌥', '⇧'] : ['Ctrl', 'Alt', 'Shift'];

/** Keys as they are printed on a keyboard: keys('ctrl', 'D') is "Ctrl+D", or "⌘D" on a Mac. */
export const keys = (...all: string[]): string =>
    all.map((key) => ({ ctrl: CTRL, alt: ALTER, shift: SHIFTS })[key] ?? key).join(APPLE ? '' : '+');
