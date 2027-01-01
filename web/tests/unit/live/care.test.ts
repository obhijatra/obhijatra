// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { effectScope, reactive } from 'vue';
import {
    draftOf,
    gatherable,
    newDraft,
    surveyOf,
    withoutBlanks,
    withStepsOf,
} from '@/console/areas/live/draft';
import { ApiError } from '@/lib/api/client';
import type { LiveContent, LiveInteraction, LiveItem } from '@/lib/api/types.gen';
import { judged, type Tried } from '@/live/check/network';
import { Mine, type Result } from '@/live/mine';
import { type Event, sessionWith, Ticket } from '@/live/ticket';
import { useEntries } from '@/polls/entries';
import { emptyRoom } from '@/polls/room';
import { useSettle } from '@/polls/settle';
import { similar } from '@/polls/similar';

// The parts of live sessions that hold on to what somebody has written when something else goes wrong.

beforeEach(() => {
    vi.useFakeTimers();
    localStorage.clear();
});
afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
});
const tick = (ms = 0) => vi.advanceTimersByTimeAsync(ms);

describe('what goes on by itself', () => {
    const someone = (ticket: Ticket, sent: Event[]) =>
        new Mine(
            ticket,
            reactive(emptyRoom()),
            (events) => {
                sent.push(...events);
                const all = events.map((e) => ({ id: e.id, result: 'refused' as const, code: 'too_fast' }));
                return Promise.resolve({ results: all, rev: 1 });
            },
            () => Date.now(),
            () => {},
        );
    const ask = (mine: Mine) => mine.do('item', { target: 'q', value: { item: 'i1', text: 'Mine' } });

    it('ends when somebody leaves, and nothing of theirs is there for the next person on this phone', async () => {
        const ticket = new Ticket('shared');
        const sent: Event[] = [];
        const mine = someone(ticket, sent);
        ask(mine);
        await tick();
        expect(sent).toHaveLength(1);
        mine.stop();
        ticket.forget();
        await tick(60_000);
        ask(mine); // also what a page still does in its last moment
        expect(sent).toHaveLength(1);
        expect(new Ticket('shared').waiting()).toEqual([]);
        expect(localStorage).toHaveLength(0);
    });

    it('goes on once, and not twice, when the page joins again with the same ticket', async () => {
        const ticket = new Ticket('back');
        const mine = someone(ticket, []);
        ask(mine);
        await tick();
        mine.stop();
        const sent: Event[] = [];
        const next = someone(ticket, sent);
        next.start();
        await tick(5_000);
        expect(ticket.waiting()).toHaveLength(1);
        await tick(6_000);
        expect(sent).toHaveLength(2); // at once, and after the pause that the server wants
        expect(ticket.waiting()).toHaveLength(1);
        next.stop();
    });
});

describe('what this browser keeps', () => {
    /** The same storage without room for anything more. */
    const full = () =>
        vi.stubGlobal(
            'localStorage',
            new Proxy(localStorage, {
                get(all, what) {
                    if (what === 'setItem')
                        return () => {
                            throw new DOMException('no room', 'QuotaExceededError');
                        };
                    const it: unknown = Reflect.get(all, what);
                    return typeof it === 'function' ? it.bind(all) : it;
                },
            }),
        );

    it('goes on in memory when there is no room, with numbers that still grow', () => {
        const ticket = new Ticket('full');
        ticket.token = 'secret';
        const first = ticket.keep({ type: 'answer', target: 'p', value: { step: 1 } });
        expect(ticket.loose).toBe(false);
        full();
        const second = ticket.keep({ type: 'answer', target: 'p', value: { step: 2 } });
        const third = ticket.keep({ type: 'answer', target: 'p', value: { step: 3 } });
        expect([first, second, third].map((e) => e.seq)).toEqual([1, 2, 3]);
        expect(ticket.waiting().map((e) => e.seq)).toEqual([1, 2, 3]);
        // The page can say that this is lost when it is closed.
        expect(ticket.loose).toBe(true);
        for (const e of [first, second, third]) ticket.done(e.id);
        expect(ticket.waiting()).toEqual([]);
        vi.unstubAllGlobals();
        ticket.atLeast(9);
        expect(ticket.loose).toBe(false);
        expect(new Ticket('full').keep({ type: 'clear', target: 'p' }).seq).toBe(10);
    });

    it('finds the session again under the last code that was heard, and forgets all of it', () => {
        const ticket = new Ticket('s1');
        // Without having joined there is nothing to come back to.
        ticket.heardCode('OLD');
        expect(ticket.known).toBe(false);
        expect(ticket.key).toBe(ticket.key);
        ticket.heardCode('NEW');
        expect(sessionWith('NEW')).toBeUndefined();
        ticket.token = 'secret';
        expect(sessionWith('NEW')).toBe('s1');
        expect(sessionWith('OLD')).toBeUndefined();
        ticket.keep({ type: 'answer', target: 'p', value: {} });
        new Ticket('s1').forget();
        expect([ticket.known, ticket.token, ticket.waiting().length]).toEqual([false, '', 0]);
        expect(sessionWith('NEW')).toBeUndefined();
    });
});

describe('what became of something', () => {
    let results: (e: Event) => Partial<Result>;
    let room: ReturnType<typeof emptyRoom>;
    let heard: string[];
    let doubts: number;
    const make = () => {
        const mine = new Mine(
            new Ticket('s1'),
            room,
            (events) =>
                Promise.resolve({
                    results: events.map((e) => ({ id: e.id, result: 'taken' as const, ...results(e) })),
                    rev: 5,
                }),
            Date.now,
            () => {},
            (e, r) => void heard.push(`${e.type} ${r.result}`),
            () => void doubts++,
        );
        mine.start();
        return mine;
    };
    beforeEach(() => {
        room = emptyRoom();
        heard = [];
        doubts = 0;
        results = () => ({});
    });

    it('brings back what was refused, and leaves what counts when a change came too late', async () => {
        const mine = make();
        mine.do('answer', { target: 'p', value: { other: 'A ferry' } });
        await tick();
        results = () => ({ result: 'refused', code: 'value_invalid' });
        mine.do('answer', { target: 'p', value: { other: 'A ferry at night' } });
        await tick();
        expect(mine.answer('p')).toEqual({
            value: { other: 'A ferry at night' },
            fate: 'refused',
            code: 'value_invalid',
        });
        results = () => ({ result: 'late' });
        mine.do('answer', { target: 'p', value: { other: 'Too late' } });
        await tick();
        expect(mine.answer('p')).toEqual({ value: { other: 'A ferry' }, fate: 'late', counts: true });
        // Nothing was there before: it does not count, and the person sees what it was.
        mine.do('answer', { target: 'q', value: { step: 2 } });
        await tick();
        expect(mine.answer('q')).toEqual({ value: { step: 2 }, fate: 'late' });
        // In a quiz the first answer counts.
        results = () => ({ result: 'refused', code: 'answered' });
        mine.do('answer', { target: 'p', value: { step: 9 } });
        await tick();
        expect(mine.answer('p')).toMatchObject({ value: { other: 'A ferry' }, counts: true });
    });

    it('keeps a reply until the server has it, and says when it waits for a host', async () => {
        const mine = make();
        mine.do('name', { value: { name: 'Rahima' } });
        await tick();
        results = () => ({ result: 'refused', code: 'too_long' });
        mine.do('reply', { target: 'q1', value: { item: 'r1', text: 'Yes', named: true } });
        expect(mine.replies('q1')).toMatchObject([{ id: 'r1', name: 'Rahima', fate: 'sending' }]);
        await tick();
        expect(mine.replies('q1')).toMatchObject([{ id: 'r1', fate: 'refused', code: 'too_long' }]);
        mine.drop('r1');
        expect(mine.replies('q1')).toEqual([]);
        results = () => ({ state: 'waiting' });
        mine.do('reply', { target: 'q1', value: { item: 'r2', text: 'No', named: false } });
        await tick();
        expect(mine.replies('q1')).toMatchObject([{ id: 'r2', text: 'No', state: 'waiting', fate: 'sent' }]);
        expect(mine.replies('q1')[0]!.name).toBeUndefined();
        expect(mine.replies('q2')).toEqual([]);
        mine.do('withdraw', { target: 'r2', value: {} });
        expect(mine.replies('q1')).toEqual([]);
        await tick();
        expect([mine.replies('q1'), mine.isRemoved('r2')]).toEqual([[], true]);
        expect(heard).toEqual(['name taken', 'reply refused', 'reply taken', 'withdraw taken']);
    });

    it('takes what a server says that has started again, though its numbers are smaller', async () => {
        room.rev = 20;
        const mine = make();
        mine.do('answer', { target: 'p', value: { step: 5 } });
        await tick();
        const all = { rev: 3, time: 0, all: true, me: { answers: {} } };
        const fresh = { ...emptyRoom(), rev: 3, me: { answers: {} } };
        expect(mine.over(fresh, all).me.answers).toEqual({});
    });

    it('says at once that nobody answers', async () => {
        const mine = new Mine(
            new Ticket('s2'),
            room,
            () => Promise.reject(new ApiError(0, 'offline')),
            Date.now,
            () => {},
            undefined,
            () => void doubts++,
        );
        mine.do('answer', { target: 'p', value: { step: 5 } });
        await tick(10_000);
        expect(doubts).toBe(1);
        mine.stop();
    });
});

describe('a list of entries', () => {
    const item = (id: string): LiveItem => ({ id, text: id }) as LiveItem;
    const setUp = (pages: () => string[][], changed = 1, broken = false) => {
        const totals = reactive({ changed, sort: 'new' });
        const asked: string[] = [];
        const scope = effectScope();
        const list = scope.run(() =>
            useEntries(
                (query) => {
                    asked.push(query);
                    if (broken) return Promise.reject(new ApiError(0, 'offline'));
                    const at = Number(new URLSearchParams(query).get('cursor') ?? 0);
                    const all = pages();
                    return Promise.resolve(
                        Response.json({
                            items: all[at]!.map(item),
                            changed: totals.changed,
                            ...(at + 1 < all.length && { next: String(at + 1) }),
                        }),
                    );
                },
                { changed: () => totals.changed, filter: () => ({ sort: totals.sort }), every: 1_000 },
            ),
        )!;
        return { totals, asked, list, scope, breaks: (b: boolean) => (broken = b) };
    };
    const ids = (l: { items: readonly LiveItem[] }) => l.items.map((i) => i.id).join('');

    it('keeps as many pages fresh as somebody has looked at, each entry once', async () => {
        let pages = [['a', 'b'], ['c', 'd'], ['e']];
        const { totals, asked, list, scope } = setUp(() => pages);
        await tick();
        expect([ids(list), list.more]).toEqual(['ab', true]);
        await list.next();
        expect([ids(list), list.more]).toEqual(['abcd', true]);
        // One comes in at the top, and while the pages are fetched the last of the first page moves on.
        pages = [
            ['x', 'a', 'b'],
            ['b', 'c'],
            ['d', 'e'],
        ];
        asked.length = 0;
        totals.changed = 2;
        await tick(999);
        expect(asked).toEqual([]);
        await tick(1);
        expect(asked).toEqual(['sort=new', 'sort=new&cursor=1']);
        expect(ids(list)).toBe('xabc');
        // Another order starts at the top again.
        totals.sort = 'liked';
        await tick();
        expect(asked.slice(2)).toEqual(['sort=liked']);
        scope.stop();
    });

    it('fetches everything to print it, and no more than before from then on', async () => {
        const { totals, asked, list, scope } = setUp(() => [['a'], ['b'], ['c'], ['d']]);
        await tick();
        const over = await list.whole();
        expect([ids(list), list.more]).toEqual(['abcd', false]);
        // Something new arrives while another list is still on its way to the paper.
        totals.changed = 2;
        await tick(1_000);
        expect([ids(list), list.more]).toEqual(['abcd', false]);
        over();
        asked.length = 0;
        totals.changed = 3;
        await tick(1_000);
        expect(asked).toEqual(['sort=new']);
        scope.stop();
    });

    it('tries again after a failure, and after a new start of the server', async () => {
        const { totals, asked, list, scope, breaks } = setUp(() => [['a']], 7, true);
        await tick();
        expect([ids(list), list.error instanceof ApiError]).toEqual(['', true]);
        breaks(false);
        await tick(5_000);
        expect([ids(list), list.error]).toEqual(['a', null]);
        asked.length = 0;
        totals.changed = 1;
        await tick(1_000);
        expect(asked).toHaveLength(1);
        // Nothing has changed, so nothing is asked.
        await tick(60_000);
        expect(asked).toHaveLength(1);
        scope.stop();
        totals.changed = 2;
        await tick(60_000);
        expect(asked).toHaveLength(1);
    });
});

describe('writing a poll that others lead', () => {
    const options = (...texts: string[]) => texts.map((text, i) => ({ id: `${i}`, text }));
    const saved = (content: LiveContent, some: Partial<LiveInteraction> = {}): LiveInteraction =>
        ({
            id: 'i',
            kind: 'choice',
            title: 'T',
            results: 'hidden',
            state: 'live',
            position: 1,
            content,
            ...some,
        }) as LiveInteraction;

    it('counts no empty lines when people can choose several', () => {
        const of = (content: LiveContent) => {
            const { min, max } = withoutBlanks({ ...newDraft('choice'), content }).content;
            return [min, max];
        };
        expect(of({ options: options('A', 'B', ''), min: 1, max: 3 })).toEqual([1, 2]);
        expect(of({ options: options('A', 'B', ''), min: 3, max: 3, other: true })).toEqual([3, 3]);
        expect(of({ options: options('A', 'B', ''), min: 3, max: 3 })).toEqual([2, 2]);
    });

    it('ranks all, also when an option comes or goes', () => {
        const ranking = saved({ options: options('A', 'B', 'C'), rank: 3 }, { kind: 'ranking' });
        const draft = draftOf(ranking);
        expect(draft.content.rank).toBe(0);
        draft.content.options!.push({ id: 'n', text: 'D' });
        expect(withoutBlanks(draft).content.rank).toBe(0);
        // The first two stay the first two, as long as there are more.
        const two = draftOf(saved({ options: options('A', 'B', 'C'), rank: 2 }, { kind: 'ranking' }));
        expect(two.content.rank).toBe(2);
        two.content.options!.pop();
        expect(withoutBlanks(two).content.rank).toBe(0);
        const parts = [{ id: 'p', kind: 'ranking', title: '?', options: options('A', 'B'), rank: 2 }];
        expect(draftOf(saved({ parts }, { kind: 'survey' })).content.parts![0]!.rank).toBe(0);
    });

    it('gathers polls into one survey', () => {
        const choice = saved(
            { options: options('A', 'B'), min: 1, max: 1, stays: true },
            { state: 'draft', title: 'Which?', picture: 'p' },
        );
        const text = saved({ length: 200, moderated: true }, { state: 'draft', kind: 'text', title: 'Why?' });
        const right = [{ id: 'a', text: 'A', correct: true }];
        const all = [
            choice,
            text,
            { ...choice, state: 'live' as const },
            saved({ options: right }, { state: 'draft' }),
            saved({}, { state: 'draft', kind: 'questions' }),
        ];
        // Not one that has begun, that has a right answer, or that is a list of its own.
        expect(all.map(gatherable)).toEqual([true, true, false, false, false]);

        const { kind, title, content } = surveyOf('About today', [choice, text]);
        expect([kind, title]).toEqual(['survey', 'About today']);
        const [first, second] = content.parts!;
        expect(first).toMatchObject({ kind: 'choice', title: 'Which?', picture: 'p', max: 1 });
        expect(first!.options!.map((o) => o.text)).toEqual(['A', 'B']);
        expect(first).not.toHaveProperty('stays');
        expect(second).toEqual({ id: expect.any(String), kind: 'text', title: 'Why?', length: 200 });
        expect(first!.id).not.toBe(second!.id);

        // Hidden results stay hidden, and texts that a host wanted to read first are not on the wall by themselves.
        const results = (...polls: LiveInteraction[]) => surveyOf('About today', polls).results;
        const open = { ...choice, results: 'shown' };
        const texts = { ...text, results: 'shown' };
        const free = { ...texts, content: { length: 200 } };
        expect(results(open, free)).toBe('shown');
        expect(results(open, texts)).toBe('hidden');
        expect(results(choice, free)).toBe('hidden');
    });

    it('leaves the steps of others as they are now', () => {
        const before = saved({ asking: true, voting: true, length: 200 }, { kind: 'questions' });
        const draft = { ...draftOf(before), title: 'Ask the doctor' };
        const now = saved({ voting: true, length: 200 }, { kind: 'questions', results: 'shown' });
        expect(withStepsOf(draft, before, now)).toMatchObject({
            title: 'Ask the doctor',
            results: 'shown',
            content: { asking: false, voting: true },
        });
        // What was changed here goes first.
        const mine = { ...draftOf(saved({})), results: 'shown' };
        expect(withStepsOf(mine, saved({}), saved({}))).toMatchObject({ results: 'shown' });
        expect(withStepsOf(mine, saved({}), saved({})).content.asking).toBeUndefined();
        // The order on the screen is chosen with a button too, from the start of the poll on.
        const ideas = (sort: string, state: string) => saved({ sort, length: 200 }, { kind: 'ideas', state });
        const order = (state: string) =>
            withStepsOf(draftOf(ideas('new', state)), ideas('new', state), ideas('star', state)).content.sort;
        expect([order('live'), order('draft')]).toEqual(['star', 'new']);
    });
});

it('a question is like another one when most of its words are there, whatever their endings', () => {
    const all = [
        'When will the road to the school be repaired?',
        'Who pays for the new well?',
        'স্কুলের রাস্তা কবে মেরামত হবে?',
    ].map((text) => ({ text }));
    const like = (text: string) => similar(text, all).map((x) => all.indexOf(x));
    expect(like('when will the roads be repaired')).toEqual([0]);
    expect(like('স্কুলের রাস্তার মেরামত কবে')).toEqual([2]);
    expect(like('Who is it for?')).toEqual([]);
    // One or two words say too little.
    expect(like('the school')).toEqual([]);
    expect(like('')).toEqual([]);
    expect(similar('one two three', Array(5).fill({ text: 'Three, two, one!' }))).toHaveLength(2);
});

it('a second press is part of the first for a moment, counted from the last step', async () => {
    const scope = effectScope();
    const settle = scope.run(() => useSettle())!;
    expect(settle.on).toBe(false);
    settle.begin();
    await tick(600);
    settle.begin();
    await tick(600);
    expect(settle.on).toBe(true);
    await tick(400);
    expect(settle.on).toBe(false);
    scope.stop();
});

describe('trying out a network', () => {
    const tried = (o: Partial<Tried> = {}): Tried => ({
        trips: [40, 45, 50, 400],
        lost: 0,
        signs: [0, 400, 800, 1_200, 1_600],
        ...o,
    });

    it('is judged by what is usual, what is slowest, what got lost and how updates come', () => {
        expect(judged(tried())).toBe('good');
        expect(judged(tried({ trips: [600, 700, 40] }))).toBe('slow');
        expect(judged(tried({ trips: [40, 40, 4_000] }))).toBe('slow');
        expect(judged(tried({ lost: 1 }))).toBe('slow');
        expect(judged(tried({ signs: [900, 900, 901, 902, 902] }))).toBe('slow');
        expect(judged(tried({ signs: [0, 1_600] }))).toBe('slow');
        expect(judged(tried({ trips: [2_500, 2_600, 100] }))).toBe('bad');
        expect(judged(tried({ trips: [], lost: 3, signs: [] }))).toBe('bad');
    });
});
