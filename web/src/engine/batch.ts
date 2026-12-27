// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RootNode } from '@getodk/xforms-engine';
import { shallowReactive } from 'vue';

const TARGET = 'navigationTarget';

/** What the root can do and the engine's own types do not say. */
interface Movable {
    readonly scope: { runTask(task: () => void): void };
    setNavigationTarget(nodeId: string): void;
}

/**
 * Lets the engine follow many changes at once. It works out everything that depends on a value as soon as that is
 * written, and offers no way to put this off. Only what is written during its own updates waits for their end.
 * The one code of ours that runs there is the state it keeps for us, so a change of the node it would go to,
 * which this app does not use, serves as the start of an update.
 */
export class Batch {
    private work: (() => void) | null = null;
    private count = 0;

    /** For the engine, which calls it for the state of every node. */
    readonly stateFactory = <T extends object>(initial: T): T => {
        const state = shallowReactive(initial) as T;
        if (!(TARGET in initial)) return state;
        return new Proxy(state, {
            set: (target, key, value) => {
                const isSet = Reflect.set(target, key, value);
                if (key === TARGET) this.doWork();
                return isSet;
            },
        });
    };

    run(root: RootNode, work: () => void): void {
        const movable = root as unknown as Movable;
        // In the root's scope what the work reads does not become a reason to do it again.
        this.work = () => movable.scope.runTask(work);
        movable.setNavigationTarget(`batch:${++this.count}`);
        // Never without the work, only slower, should the engine stop telling.
        this.doWork();
    }

    private doWork(): void {
        const { work } = this;
        this.work = null;
        work?.();
    }
}
