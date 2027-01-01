// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { listIn, newDraft, problems, withoutBlanks } from '@/console/areas/live/draft';
import { h } from '@/console/areas/live/words';
import { ApiError } from '@/lib/api/client';
import type { LiveInteraction, LiveState } from '@/lib/api/types.gen';
import { setLocale } from '@/lib/i18n';
import { Mine, type Post, type Result } from '@/live/mine';
import { type Event, Ticket, tidyTickets } from '@/live/ticket';
import { nextStep, onward } from '@/polls/course';
import { eventsIn, Follower } from '@/polls/follow';
import { emptyRoom, KINDS, merged, plainCode, shuffled, spacedCode, toType } from '@/polls/room';
import { resultsInWords } from '@/polls/results/spoken';
import { isEmpty, likeAList, problemWith, tidied } from '@/polls/value';
import { w } from '@/polls/words';

beforeAll(async () => {
    await setLocale('en');
    await Promise.all([w.load(), h.load()]);
});

const poll = (id: string, some: object = {}): LiveInteraction =>
    ({
        id,
        kind: 'choice',
        title: id,
        state: 'live',
        results: 'shown',
        position: 1,
        content: {},
        ...some,
    }) as LiveInteraction;
const news = (rev: number, some: object = {}): LiveState => ({ rev, time: Date.now(), ...some }) as LiveState;

describe('news of a session', () => {
    it('puts whole things in the place of those it has, in the order of the hosts', () => {
        let room = merged(
            emptyRoom(),
            news(5, {
                all: true,
                interactions: [poll('b', { position: 2 }), poll('a')],
                me: { name: 'Rahima', answers: { a: { seq: 1, value: {} } } },
            }),
        );
        expect(room.interactions.map((i) => i.id)).toEqual(['a', 'b']);
        const same = room.interactions;
        room = merged(room, news(6, { me: { name: 'Mst. Rahima' } }));
        // Nothing about the polls: nothing on the page has to be drawn again.
        expect(room.interactions).toBe(same);
        expect(room.me).toEqual({ name: 'Mst. Rahima', answers: { a: { seq: 1, value: {} } } });
        room = merged(room, news(7, { interactions: [poll('a', { position: 3, title: 'New' })] }));
        expect(room.interactions.map((i) => i.title)).toEqual(['b', 'New']);
        room = merged(room, news(8, { gone: ['b'] }));
        expect(room.interactions.map((i) => i.id)).toEqual(['a']);
        // With everything, what is not in it is gone.
        room = merged(room, news(9, { all: true }));
        expect([room.interactions, room.me]).toEqual([[], {}]);
    });

    it('takes a code as people type it, and shows it easy to read', () => {
        expect(plainCode(' ৪৮২ 913 ')).toBe('482913');
        expect(plainCode('Training-7')).toBe('training-7');
        expect(spacedCode('482913')).toBe('482 913');
        expect(spacedCode('training-7')).toBe('training-7');
    });

    it('an address to type has https:// in front where it leads nowhere without it', () => {
        expect(toType('https://survey.example.org/live', false)).toBe('survey.example.org/live');
        expect(toType('https://192.168.1.10/live', true)).toBe('https://192.168.1.10/live');
        expect(toType('https://192.168.1.10:8443/live', false)).toBe('https://192.168.1.10:8443/live');
        expect(toType('http://localhost:8080/live', false)).toBe('localhost:8080/live');
    });

    it('gives each person an order of options that stays the same', () => {
        const options = 'abcdefgh'.split('').map((id) => ({ id, text: id }));
        const ids = (seed: string) =>
            shuffled(options, seed)
                .map((o) => o.id)
                .join('');
        expect(ids('one')).toBe(ids('one'));
        // Fair: over many people, every option is first about equally often.
        const first = new Map<string, number>();
        for (let i = 0; i < 4_000; i++) {
            const o = ids(`person ${i}`)[0]!;
            first.set(o, (first.get(o) ?? 0) + 1);
        }
        for (const o of options) {
            expect(first.get(o.id)).toBeGreaterThan(400);
            expect(first.get(o.id)).toBeLessThan(600);
        }
    });
});

describe('the stream', () => {
    it('is cut into events, however it arrives', () => {
        const all = 'id: 1\ndata: {"rev":1}\n\n: still here\n\nid: 2\ndata: {"rev"';
        expect(eventsIn(all)).toEqual({ events: ['{"rev":1}'], rest: 'id: 2\ndata: {"rev"' });
        expect(eventsIn('data: a\ndata: b\n\n')).toEqual({ events: ['a\nb'], rest: '' });
    });

    const json = (body: unknown) => new Response(JSON.stringify(body));

    beforeEach(() => void vi.useFakeTimers());
    afterEach(() => void vi.useRealTimers());

    it('is replaced by questions where it does not come through, and tried again later', async () => {
        const asked: string[] = [];
        const follower = new Follower((path, signal) => {
            asked.push(path.split('?')[0]!);
            if (path === 'state') return Promise.resolve(json(news(1, { all: true })));
            if (path.startsWith('changes')) return Promise.resolve(new Response(null, { status: 204 }));
            // Begins, and then nothing ever comes.
            return Promise.resolve(
                new Response(
                    new ReadableStream({
                        start: (c) => signal.addEventListener('abort', () => c.error(new Error('given up'))),
                    }),
                ),
            );
        });
        follower.start();
        await vi.advanceTimersByTimeAsync(5_100);
        expect(asked).toEqual(['state', 'updates', 'changes']);
        await vi.advanceTimersByTimeAsync(20_000);
        expect(asked.filter((a) => a === 'changes').length).toBeGreaterThan(5);
        expect(asked.filter((a) => a === 'updates')).toHaveLength(1);
        expect(follower.link.value).toBe('here');
        await vi.advanceTimersByTimeAsync(110_000);
        expect(asked.filter((a) => a === 'updates')).toHaveLength(2);
        follower.stop();
        const n = asked.length;
        await vi.advanceTimersByTimeAsync(60_000);
        expect(asked).toHaveLength(n);
    });

    it('is asked for again more and more slowly while the server is away, and says so', async () => {
        let there = false;
        const at: number[] = [];
        const follower = new Follower((path) => {
            at.push(Date.now());
            if (!there) return Promise.reject(new ApiError(0, 'offline'));
            if (path === 'state') return Promise.resolve(json(news(3, { all: true })));
            return Promise.resolve(new Response(new ReadableStream()));
        });
        follower.start();
        await vi.advanceTimersByTimeAsync(120_000);
        expect(follower.link.value).toBe('lost');
        // About every 15 seconds in the end, and not all at the same moment.
        expect(at.length).toBeGreaterThan(7);
        expect(at.length).toBeLessThan(25);
        there = true;
        follower.nudge();
        await vi.advanceTimersByTimeAsync(10);
        expect(follower.link.value).toBe('here');
        expect(follower.room.rev).toBe(3);
        follower.stop();
    });

    it('does not stand in the way of a question that somebody asks beside it', async () => {
        let there = true;
        let rev = 1;
        const follower = new Follower((path, signal) => {
            if (!there || path.startsWith('updates'))
                return new Promise((_, no) =>
                    signal.addEventListener('abort', () => no(new DOMException('', 'AbortError'))),
                );
            if (path === 'state') return Promise.resolve(json(news(rev, { all: true })));
            return Promise.resolve(
                path === `changes?after=${rev}` ? new Response(null, { status: 204 }) : json(news(rev)),
            );
        });
        follower.start();
        await vi.advanceTimersByTimeAsync(10);
        // The stream is held back, and the question brings the news.
        rev = 2;
        await follower.look();
        expect([follower.room.rev, follower.link.value]).toEqual([2, 'here']);

        there = false;
        const unheard = expect(follower.look(8_000)).rejects.toThrow();
        await vi.advanceTimersByTimeAsync(8_010);
        await unheard;
        expect(follower.link.value).toBe('lost');
        // However often somebody asks, it comes back as soon as the network does.
        for (let i = 0; i < 40; i++) {
            void follower.look(8_000).catch(() => {});
            await vi.advanceTimersByTimeAsync(1_000);
        }
        expect(follower.link.value).toBe('lost');
        [there, rev] = [true, 3];
        await follower.look();
        expect([follower.room.rev, follower.link.value]).toEqual([3, 'here']);
        follower.stop();
    });

    it('stops when the server has said no for good, and leaves old news out', async () => {
        const gone = new Follower(() => Promise.reject(new ApiError(404, 'not_found')));
        gone.start();
        await vi.advanceTimersByTimeAsync(10);
        expect(gone.refused.value?.code).toBe('not_found');

        const pieces = [news(7, { session: { name: 'Now' } }), news(6, { session: { name: 'Before' } })].map(
            (x) => `data: ${JSON.stringify(x)}\n\n`,
        );
        const follower = new Follower((path) =>
            Promise.resolve(path === 'state' ? json(news(5, { all: true })) : new Response(pieces.join(''))),
        );
        follower.start();
        await vi.advanceTimersByTimeAsync(10);
        expect([follower.room.rev, follower.room.session?.name]).toEqual([7, 'Now']);
        follower.stop();
    });
});

describe('what a participant has done', () => {
    let ticket: Ticket;
    let room: ReturnType<typeof emptyRoom>;
    let sent: Event[][];
    let answer: (events: Event[]) => Promise<{ results: Result[]; rev: number }>;
    let again: number;
    const post: Post = (events) => {
        sent.push(events);
        return answer(events);
    };
    const taken = (events: Event[]) =>
        Promise.resolve({ results: events.map((e) => ({ id: e.id, result: 'taken' as const })), rev: 9 });
    const make = () => {
        const mine = new Mine(ticket, room, post, Date.now, () => void again++);
        mine.start();
        return mine;
    };
    const tick = (ms = 0) => vi.advanceTimersByTimeAsync(ms);

    beforeEach(() => {
        vi.useFakeTimers();
        localStorage.clear();
        ticket = new Ticket('s1');
        room = emptyRoom();
        sent = [];
        again = 0;
        answer = taken;
    });
    afterEach(() => void vi.useRealTimers());

    it('waits here until the server has said what became of it, also over a reload', async () => {
        answer = () => Promise.reject(new ApiError(0, 'offline'));
        const mine = make();
        mine.do('answer', { target: 'p', value: { options: ['a'] } });
        await tick();
        expect(mine.answer('p')).toEqual({ value: { options: ['a'] }, fate: 'sending' });
        // A second thought takes the place of the first one, which is not on its way at the moment.
        mine.do('answer', { target: 'p', value: { options: ['b'] } });
        expect(mine.waiting).toHaveLength(1);
        mine.stop();

        answer = taken;
        const later = make();
        await tick();
        expect(sent.at(-1)!.map((e) => [e.seq, e.value])).toEqual([[2, { options: ['b'] }]]);
        expect(later.answer('p')).toEqual({ value: { options: ['b'] }, fate: 'sent' });
        expect(new Ticket('s1').waiting()).toEqual([]);
    });

    it('says what was not taken and why, until it is done again', async () => {
        const mine = make();
        answer = (events) =>
            Promise.resolve({
                results: events.map((e) => ({ id: e.id, result: 'refused' as const, code: 'not_open' })),
                rev: 1,
            });
        mine.do('answer', { target: 'p', value: { step: 3 } });
        await tick();
        expect(mine.answer('p')).toMatchObject({ fate: 'refused', code: 'not_open' });
        answer = taken;
        mine.do('answer', { target: 'p', value: { step: 4 } });
        await tick();
        expect(mine.answer('p')).toEqual({ value: { step: 4 }, fate: 'sent' });
    });

    it('finds the one event that the server does not read, and sends the others', async () => {
        answer = () => Promise.reject(new ApiError(0, 'offline'));
        const mine = make();
        for (const target of ['p', 'q', 'r'])
            mine.do('answer', { target, value: target === 'q' ? { step: -1 } : { step: 2 } });
        await tick();
        answer = (events) =>
            events.some((e) => e.target === 'q')
                ? Promise.reject(new ApiError(422, 'invalid_input'))
                : taken(events);
        mine.nudge();
        await tick(100);
        expect(mine.waiting).toHaveLength(0);
        expect(['p', 'q', 'r'].map((t) => mine.answer(t)!.fate)).toEqual(['sent', 'refused', 'sent']);
    });

    it('goes again by itself when the server wants a pause', async () => {
        const mine = make();
        answer = (events) =>
            Promise.resolve({
                results: events.map((e) => ({ id: e.id, result: 'refused' as const, code: 'too_fast' })),
                rev: 1,
            });
        mine.do('item', { target: 'q', value: { item: 'i1', text: 'Why?' } });
        await tick();
        expect(mine.items('q')).toMatchObject([{ id: 'i1', text: 'Why?', fate: 'sending' }]);
        answer = taken;
        await tick(11_000);
        expect(sent).toHaveLength(2);
        expect(sent[1]![0]!.id).not.toBe(sent[0]![0]!.id);
        expect(mine.items('q')).toMatchObject([{ id: 'i1', text: 'Why?', fate: 'sent' }]);
    });

    it('joins again when the server knows this person no more', async () => {
        answer = () => Promise.reject(new ApiError(401, 'join_first'));
        const mine = make();
        mine.do('vote', { target: 'i', value: { vote: 1 } });
        await tick();
        expect(again).toBe(1);
        expect(mine.vote('i')).toBe(1);
        expect(ticket.waiting()).toHaveLength(1);
    });

    it('does not let older news take an answer off the screen', async () => {
        const mine = make();
        mine.do('answer', { target: 'p', value: { step: 5 } });
        await tick();
        const old = news(8, { me: { answers: { p: { seq: 0, value: { step: 1 } } } } });
        expect(mine.over(merged(room, old), old).me.answers!['p']!.value).toEqual({ step: 5 });
        const newer = news(10, { me: { answers: {} } });
        expect(mine.over(merged(room, newer), newer).me.answers).toEqual({});
    });

    it('forgets sessions that nobody has opened for a long time', () => {
        ticket.token = 'secret';
        new Ticket('s2').token = 'other';
        tidyTickets(Date.now() + 119 * 86_400_000);
        expect(new Ticket('s1').token).toBe('secret');
        new Ticket('s2').forget();
        tidyTickets(Date.now() + 121 * 86_400_000);
        expect(localStorage.length).toBe(0);
    });
});

describe('the course of a session', () => {
    const quiz = (step: object, board = 'each') =>
        poll('quiz', { kind: 'quiz', step: { of: 2, ...step }, content: { board } });

    it('goes through a quiz with one button', () => {
        const steps = (board: string) =>
            [
                { phase: 'wait' },
                { phase: 'ask', n: 1, asked: [1] },
                { phase: 'stop', n: 1, asked: [1] },
                { phase: 'answer', n: 1, asked: [1] },
                { phase: 'board', n: 1, asked: [1] },
                { phase: 'answer', n: 2, asked: [1, 2] },
                { phase: 'final', n: 2, asked: [1, 2] },
            ].map((s) => {
                const next = nextStep(quiz(s, board));
                return next && [next.do, next.n].filter(Boolean).join(' ');
            });
        expect(steps('each')).toEqual(['ask 1', 'stop', 'answer', 'board', 'ask 2', 'final', null]);
        expect(steps('end')).toEqual(['ask 1', 'stop', 'answer', 'ask 2', 'ask 2', 'final', null]);
        // A question that was left out comes at the end.
        expect(nextStep(quiz({ phase: 'answer', n: 2, asked: [2] }, 'end'))).toEqual({ do: 'ask', n: 1 });
    });

    it('goes on to the next poll, past the questions of the audience', () => {
        const all = [
            poll('a'),
            poll('q', { kind: 'questions', position: 2 }),
            poll('b', { state: 'draft', position: 3 }),
        ];
        const at = (focus: string) => onward({ session: { focus } as never, interactions: all });
        expect(at('')).toEqual({ do: 'focus', interaction: 'a' });
        expect(at('a')).toEqual({ do: 'start', interaction: 'b', alone: true });
        expect(at('b')).toBeNull();
    });
});

describe('writing a poll', () => {
    it('takes a list from a document without its bullets and numbers', () => {
        expect(listIn('• Rice\r\n• Jute\n\n')).toEqual(['Rice', 'Jute']);
        expect(listIn('1. Rice\n2) Jute\n3.\tFish')).toEqual(['Rice', 'Jute', 'Fish']);
        expect(listIn('১। ধান\n২। পাট')).toEqual(['ধান', 'পাট']);
        // These numbers mean something.
        expect(listIn('5. May\n12. June')).toEqual(['5. May', '12. June']);
        expect(listIn('1\n2\n3')).toEqual(['1', '2', '3']);
        expect(listIn('-5 °C\n- cold')).toEqual(['-5 °C', '- cold']);
    });

    it('leaves out lines that nobody has written in, as long as two are left', () => {
        const texts = (list: string[], fixed: number[] = [], right: number[] = []) => {
            const options = list.map((text, i) => ({ id: `${i}`, text, correct: right.includes(i) }));
            const draft = { ...newDraft('choice'), content: { options } };
            const inPart = { ...newDraft('quiz'), content: { parts: [{ id: 'p', title: '?', options }] } };
            const keep = new Set(fixed.map(String));
            const less = withoutBlanks(draft, keep).content.options!.map((o) => o.text);
            expect(withoutBlanks(inPart, keep).content.parts![0]!.options!.map((o) => o.text)).toEqual(less);
            return less;
        };
        expect(texts(['Rice', '', 'Jute', '  '])).toEqual(['Rice', 'Jute']);
        expect(texts(['Rice', '', ''])).toEqual(['Rice', '', '']);
        // Somebody has chosen it, or has marked it as right: its text was not forgotten on purpose.
        expect(texts(['Rice', '', 'Jute'], [1])).toEqual(['Rice', '', 'Jute']);
        expect(texts(['Rice', '', 'Jute'], [], [1])).toEqual(['Rice', '', 'Jute']);
    });

    it('begins every kind with what it needs, and says what is missing', () => {
        const missing = Object.fromEntries(KINDS.map((k) => [k, Object.keys(problems(newDraft(k))).sort()]));
        expect(missing).toMatchObject({ words: ['title'], text: ['title'], rating: ['title'] });
        expect(missing['choice']).toContain('content.options.0.text');
        expect(missing['quiz']).toContain('content.parts.0.title');
    });
});

describe('results for people who listen', () => {
    const options = [
        { id: 'a', text: 'Rice' },
        { id: 'b', text: 'Jute' },
    ];
    const totals = { people: 4, votes: { a: 1, b: 3 } };

    it('are the same numbers as on the page', () => {
        expect(resultsInWords('choice', { options }, totals)).toBe('The results are Jute 75% and Rice 25%.');
        expect(resultsInWords('choice', { options, figures: 'count' }, totals)).toBe(
            'The results are Jute 3 votes and Rice 1 vote.',
        );
        expect(resultsInWords('choice', { options }, { few: true, people: 2 })).toBe('');
    });
});

describe('an answer', () => {
    const asked = (kind: string, content: object) => ({ id: 'x', kind, title: 'x', content });

    it('is checked by the rules of the server before it goes', () => {
        const some = asked('choice', { min: 2, max: 3, options: [{ id: 'a', text: 'A' }], other: true });
        expect(problemWith(some, { options: ['a'] })).toBe('Choose 2 to 3.');
        expect(problemWith(some, { options: ['a'], other: ' mine ' })).toBeUndefined();
        expect(problemWith(asked('words', { length: 5 }), { words: ['  ', 'flood'] })).toBeUndefined();
        expect(problemWith(asked('words', { length: 5 }), { words: ['floods'] })).toBe(
            'This is too long. Shorten it.',
        );
        expect(problemWith(asked('text', { length: 2 }), { text: '👩‍🌾' })).toBeDefined();
        expect(problemWith(asked('rating', {}), {})).toBe('Choose a step.');
    });

    it('leaves out an option that a host has replaced meanwhile', () => {
        const options = [
            { id: 'a', text: 'A' },
            { id: 'b', text: 'B' },
        ];
        const some = asked('choice', { min: 1, max: 2, options });
        expect(problemWith(some, { options: ['a', 'gone', 'b'] })).toBeUndefined();
        expect(tidied(some, { options: ['a', 'gone', 'b'] })).toEqual({ options: ['a', 'b'] });
        expect(problemWith(some, { options: ['gone'] })).toBe('Choose as many as you like.');
        expect(isEmpty(some, { options: ['gone'] })).toBe(true);
        // Own words that a host wants no more.
        expect(tidied(some, { options: ['a'], other: 'C' })).toEqual({ options: ['a'] });
        expect(tidied(asked('choice', { options, other: true }), { options: [], other: ' C ' })).toEqual({
            options: [],
            other: 'C',
        });
        const ranking = asked('ranking', { rank: 2, options });
        expect(tidied(ranking, { order: ['gone', 'b'] })).toEqual({ order: ['b'] });
    });
});

it('sees when somebody writes a list and not one idea', () => {
    for (const text of [
        '- a well\n- a clinic',
        '১. কুয়া\n২. ক্লিনিক',
        '1) a well\n\n2) a clinic',
        'a\nb\nc\nd',
    ])
        expect(likeAList(text), text).toBe(true);
    for (const text of [
        '',
        'A second well',
        'A well.\nThe first one is far away.',
        '- a well',
        '3.5 metres\n2 wells',
    ])
        expect(likeAList(text), text).toBe(false);
});
