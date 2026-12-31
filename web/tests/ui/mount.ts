// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { createApp, defineComponent, h, nextTick, type Component } from 'vue';
import { linkHost } from '@/ui/use/link';

type Props = Record<string, unknown>;
type Slots = Record<string, (props: never) => unknown>;

/** Puts one component on the page and gives back what a test needs to press and read it. */
export function mount(component: Component, props: Props = {}, slots: Slots = {}, went: string[] = []) {
    const box = document.createElement('div');
    document.body.append(box);
    const app = createApp(defineComponent(() => () => h(component, props, slots as never)));
    app.provide(linkHost, { href: (to) => `/base/${to}`, go: (to) => void went.push(to) });
    app.mount(box);
    const all = <E extends HTMLElement>(selector: string) => [...document.body.querySelectorAll<E>(selector)];
    return {
        all,
        one: <E extends HTMLElement>(selector: string): E => {
            const el = all<E>(selector)[0];
            if (!el) throw new Error(`Nothing matches ${selector} in ${document.body.innerHTML}`);
            return el;
        },
        done: () => {
            app.unmount();
            box.remove();
        },
    };
}

export async function type(input: HTMLInputElement, text: string) {
    input.value = text;
    input.dispatchEvent(new Event('input'));
    await nextTick();
}

export async function press(el: HTMLElement, key: string, more: KeyboardEventInit = {}) {
    el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }));
    await nextTick();
}
