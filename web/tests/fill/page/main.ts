// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import '@/ui/styles/base.css';
import { createApp, defineComponent, h, ref, type VNode } from 'vue';
import type { Draft, Finished, FormSession, Question, SessionOptions } from '@/engine/types';
import { type FormSource, OpenForm, type TileSource } from '@/fill';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { composed } from '@/lib/search';
import PageOverlays from '@/ui/PageOverlays.vue';
import { startAppearance } from '@/ui/theme/theme';
import { EVERYTHING } from './everything';
import { filesOf, picture, sound } from './files';
import type { Plan, Task } from './plan';

const samples = {
    ...import.meta.glob<string>('../../../../conformance/forms/*.xml', { query: '?raw', import: 'default' }),
    ...import.meta.glob<string>('../../../../converter/samples/golden/*.xml', {
        query: '?raw',
        import: 'default',
    }),
};

/** What the page itself does with a form; the rest of `props` goes to the component as it is. */
interface Own {
    /** Drafts are kept; true when not said. */
    readonly keeps?: boolean;
    /** The form can be thrown away. */
    readonly discard?: boolean;
    /** The maps have a ground: squares with their numbers on. */
    readonly ground?: boolean;
    /** The words of the app around it for the end of the form and for help. */
    readonly slots?: boolean;
    /** Waits for `window.fillTest.start()` before opening the form. */
    readonly wait?: boolean;
}

/** What a test asks of the page, in the address: `#{"form":"types","options":{…},"props":{…}}`. */
export interface Asked {
    /** `everything`, a sample such as `forms/types` or `golden/geo_types`, or a whole form. */
    readonly form: string;
    readonly options?: Partial<SessionOptions>;
    readonly props?: Own & Record<string, unknown>;
    /** Files of the form that have gone missing. */
    readonly without?: readonly string[];
    /** Milliseconds; so that two records can be compared. */
    readonly now?: number;
    readonly lastSaved?: string;
}

const asked = JSON.parse(decodeURIComponent(location.hash.slice(1)) || '{"form":"everything"}') as Asked;
const { form, options = {}, props = {}, now, lastSaved = null, without = [] } = asked;
const sample = Object.entries(samples).find(([path]) => path.endsWith(`/${form}.xml`));
// As the server keeps it.
const xform = form === 'everything' ? EVERYTHING : composed((await sample?.[1]()) ?? form);
const files = filesOf(form);
const source: FormSource = {
    xform,
    files: (name) => (without.includes(name) ? Promise.resolve(null) : files(name)),
    lastSaved,
};
let plan: Promise<Plan> | undefined;
const all: SessionOptions = {
    mode: 'new',
    ...options,
    ...(now === undefined ? {} : { now: () => now }),
    onEvent: (e) => void (e.type === 'add' && plan?.then((p) => p.added(e.path))),
};
// Two records can only be the same if chance is the same for both.
if (now !== undefined) Math.random = () => 0.42;

const makePlan = () =>
    (plan ??= import('./plan').then(({ Plan }) => Plan.make(source, { ...all, onEvent: () => {} })));

/** The next question on the screen that needs an answer, already answered in the plan. */
async function nextTask(done: readonly string[]): Promise<Task | null> {
    const planned = await makePlan();
    const question = test.session!.page?.questions.find(
        (q) => !q.readonly && (!q.answered || q.problem) && !done.includes(q.path),
    );
    return question ? planned.task(question) : null;
}

/** Answers every question as the plan does, without the screens, with one entry in each of these repeats. */
async function answerAll(...entries: string[]): Promise<void> {
    const session = test.session!;
    const planned = await makePlan();
    for (const name of entries) {
        const repeat = session.find(name);
        if (repeat?.kind === 'repeat') repeat.add();
    }
    for (let done: string[] = [], n = 0; n < 500; n++) {
        const next = session.outline
            .map((item) => item.node)
            .find((q) => q.kind === 'question' && !q.readonly && !q.answered && !done.includes(q.path));
        if (next?.kind !== 'question') return;
        done = [...done, next.path];
        const task = planned.task(next);
        const files = {
            image: () => picture('photo.png', 640, 480),
            audio: () => sound(),
            video: () => sound(),
        };
        const file =
            files[next.type as keyof typeof files] ?? (() => new Blob(['%PDF'], { type: 'application/pdf' }));
        const value = next.type in files || next.type === 'file' ? await file() : task.value;
        if (!task.empty) (next as { setValue(value: unknown): void }).setValue(value);
    }
}

type Screen = { keep(): Promise<boolean> };

const test = {
    asked,
    source,
    options: all,
    session: null as FormSession | null,
    saved: [] as Draft[],
    finished: null as Finished | null,
    left: 0,
    /** How many of the next saves, and of the next tries to finish or to throw away, go wrong. */
    failing: { save: 0, finalise: 0, discard: 0 },
    /** What finishing a record waits for, as it does for the photos to be sealed. */
    sealing: null as Promise<void> | null,
    picture,
    sound,
    engine: () => import('@/engine'),
    nextTask,
    answerAll,
    planned: async () => (await makePlan()).finish(),
    start: () => void (open.value = true),
    screen: null as Screen | null,
};
declare global {
    interface Window {
        fillTest: typeof test;
    }
}
window.fillTest = test;

startAppearance();
await startStrings([common, errors]);
const { discard, keeps = true, ground, slots, wait, ...rest } = props;
const open = ref(!wait);
const fail = (what: keyof typeof test.failing) => {
    if (test.failing[what]-- > 0) throw new Error('no room');
};
const tiles: TileSource = {
    minZoom: 0,
    maxZoom: 16,
    attribution: 'Invented map',
    tile: (zoom, x, y) => (y % 5 === 4 ? Promise.resolve(null) : picture(`${zoom}/${x}/${y}`, 256, 256)),
};
// A record to read is a part of somebody's page; the other screens bring their own regions and headings.
const page = (inner: VNode) =>
    options.mode === 'view'
        ? h('main', { style: 'padding: var(--kds-space-page)' }, [h('h1', 'A record'), inner])
        : inner;
createApp(
    defineComponent(() => () => [
        open.value
            ? page(
                  h(
                      OpenForm,
                      {
                          source,
                          options: all,
                          ref: (el: unknown) => void (test.screen = el as Screen | null),
                          ...(keeps
                              ? {
                                    onSave: (draft: Draft) => {
                                        fail('save');
                                        test.saved.push(draft);
                                    },
                                }
                              : {}),
                          onFinalise: async (record: Finished) => {
                              await test.sealing;
                              fail('finalise');
                              test.finished = record;
                          },
                          ...(discard
                              ? {
                                    onDiscard: () => {
                                        fail('discard');
                                        test.saved = [];
                                    },
                                }
                              : {}),
                          onOpened: (opened: { session: FormSession }) =>
                              void (test.session = opened.session),
                          onLeave: () => {
                              test.left++;
                              open.value = false;
                          },
                          ...(ground ? { tiles } : {}),
                          ...rest,
                      },
                      slots
                          ? {
                                help: () => h('p', 'Call the invented office.'),
                                finished: ({ record }: { record: Finished }) =>
                                    h(
                                        'h2',
                                        { tabindex: -1, 'data-fill-focus': '' },
                                        `Done: ${record.instanceId}`,
                                    ),
                                beside: ({ question }: { question: Question }) =>
                                    h('button', `About ${question.field}`),
                            }
                          : {},
                  ),
              )
            : h('p', { id: 'left' }, test.left ? 'The form was left.' : 'Not opened yet.'),
        h(PageOverlays),
    ]),
).mount('#app');
