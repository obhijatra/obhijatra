// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { commandOf, isLetter, pageCommandOf } from '@/console/areas/builder/keys';

const key = (text: string, code = '') => {
    const parts = text.split('+');
    return {
        key: parts.at(-1)!,
        code,
        ctrlKey: parts.includes('Ctrl'),
        metaKey: parts.includes('Cmd'),
        shiftKey: parts.includes('Shift'),
        altKey: parts.includes('Alt'),
    };
};

describe('the keys of the outline', () => {
    it.each([
        ['ArrowDown', 'next'],
        ['Shift+ArrowDown', 'choose-next'],
        ['Alt+ArrowDown', 'down'],
        ['Alt+ArrowLeft', 'out'],
        [' ', 'choose'],
        ['Shift+F10', 'menu'],
        ['Ctrl+d', 'duplicate'],
        ['Ctrl+D', 'duplicate'],
        // These belong to the browser.
        ['Ctrl+ArrowDown', null],
        ['Ctrl+Shift+a', null],
        ['Alt+Shift+ArrowDown', null],
        ['F5', null],
        ['a', null],
    ])('%s: %s', (text, command) => {
        expect(commandOf(key(text), false)).toBe(command);
    });
    it('are the ones with Cmd on a Mac', () => {
        expect(commandOf(key('Cmd+d'), true)).toBe('duplicate');
        expect(commandOf(key('Ctrl+d'), true)).toBeNull();
        expect(pageCommandOf(key('Cmd+Shift+z'), true)).toBe('redo');
        expect(pageCommandOf(key('Ctrl+z'), true)).toBeNull();
    });
    it('delete with the one key for it that the computer has', () => {
        expect(commandOf(key('Delete'), false)).toBe('remove');
        expect(commandOf(key('Backspace'), false)).toBeNull();
        expect(commandOf(key('Backspace'), true)).toBe('remove');
    });
    it('work while somebody writes Bangla', () => {
        expect(commandOf(key('Ctrl+ড', 'KeyD'), false)).toBe('duplicate');
        expect(pageCommandOf(key('Ctrl+য', 'KeyZ'), false)).toBe('undo');
    });
});

it.each([
    ['Ctrl+z', 'undo'],
    ['Ctrl+Shift+Z', 'redo'],
    ['Ctrl+y', 'redo'],
    ['Ctrl+Enter', 'add'],
    ['Ctrl+Alt+z', null],
    ['z', null],
])('On the whole page %s: %s', (text, command) => {
    expect(pageCommandOf(key(text), false)).toBe(command);
});

it('A line is found by letters of any script, not by keys with other meanings', () => {
    expect(['ক', 'a', '5'].map((k) => isLetter(key(k)))).toEqual([true, true, true]);
    expect([' ', 'Enter', 'Ctrl+a', 'Alt+a'].map((k) => isLetter(key(k)))).toEqual([
        false,
        false,
        false,
        false,
    ]);
});
