// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, describe, expect, it, vi } from 'vitest';
import {
    ConverterLoadError,
    WORKBOOK_SCHEMA,
    WorkbookError,
    XlsFormConverter,
    templateURL,
    type ConvertResult,
    type LoadProgress,
    type Workbook,
} from '@/converter';
import type { Job, Request, Response } from '@/converter/protocol';

type Answer = (job: Job, worker: FakeWorker) => Partial<Response> | null;

/** Stands in for the web worker: loads at once and answers a job with what the test wants. */
class FakeWorker {
    static made: FakeWorker[] = [];
    onmessage: ((event: { data: Response }) => void) | null = null;
    onerror: ((event: unknown) => void) | null = null;
    terminated = false;
    readonly jobs: Job[] = [];

    constructor(
        private readonly answer: Answer,
        private readonly loaded: Partial<Response> = { type: 'loaded' },
    ) {
        FakeWorker.made.push(this);
    }

    postMessage(request: Request): void {
        // Like the real one, it gets a copy.
        structuredClone(request);
        if ('job' in request) this.jobs.push(request.job);
        const answer = 'job' in request ? this.answer(request.job, this) : this.loaded;
        if (answer) queueMicrotask(() => this.send({ ...answer, id: request.id } as Response));
    }

    send(message: Response): void {
        this.onmessage?.({ data: message });
    }

    terminate(): void {
        this.terminated = true;
    }
}

const result = { ok: true, problems: [] } as unknown as ConvertResult;
const done = (memory = 0) => ({ type: 'done' as const, answer: result, memory });
const bundle = { base: 'https://example.org/tools/converter-1/', files: {} };
const file = new Uint8Array([1, 2, 3]);

function converter(answer: Answer, more: { loaded?: Partial<Response>; timeLimit?: number } = {}) {
    return new XlsFormConverter({
        bundle,
        createWorker: () => new FakeWorker(answer, more.loaded) as unknown as Worker,
        ...(more.timeLimit ? { timeLimit: more.timeLimit } : {}),
    });
}

afterEach(() => {
    FakeWorker.made = [];
    vi.useRealTimers();
});

describe('XlsFormConverter', () => {
    it('loads once, at the first use', async () => {
        const c = converter(() => done());
        expect(FakeWorker.made).toHaveLength(0);
        await Promise.all([c.load(), c.convert(file), c.convert(file)]);
        await c.convert(file);
        expect(FakeWorker.made).toHaveLength(1);
        expect(FakeWorker.made[0]!.jobs).toHaveLength(3);
    });

    it('tells how far loading is', async () => {
        const seen: LoadProgress[] = [];
        const c = converter(() => done());
        const loading = c.load((progress) => seen.push(progress));
        await Promise.resolve();
        FakeWorker.made[0]!.send({
            type: 'progress',
            progress: { phase: 'start', loaded: 10, total: 10 },
        });
        await loading;
        expect(seen).toEqual([
            { phase: 'start', loaded: 10, total: 10 },
            { phase: 'ready', loaded: 10, total: 10 },
        ]);
    });

    it('passes on the name of a file, the date and the options', async () => {
        const c = converter(() => done());
        await c.convert(new File([file], 'Visit.xlsx'), { files: ['a.png'] });
        const job = FakeWorker.made[0]!.jobs[0]!;
        expect(job).toMatchObject({ op: 'convertFile', data: file, options: { fileName: 'Visit.xlsx' } });
        expect(job).toMatchObject({ options: { files: ['a.png'] } });
        expect('options' in job && job.options.today).toMatch(/^\d{4}-\d\d-\d\d$/);
    });

    it('runs one job at a time', async () => {
        const c = converter(() => null);
        const first = c.convert(file);
        const second = c.convert(file);
        await vi.waitFor(() => expect(FakeWorker.made[0]?.jobs).toHaveLength(1));
        const worker = FakeWorker.made[0]!;
        worker.send({ ...done(), id: 2 });
        await first;
        await vi.waitFor(() => expect(worker.jobs).toHaveLength(2));
        worker.send({ ...done(), id: 3 });
        await second;
    });

    it('stops a job that takes too long, and works again after it', async () => {
        vi.useFakeTimers();
        const c = converter((_, worker) => (worker === FakeWorker.made[0] ? null : done()), {
            timeLimit: 5000,
        });
        const slow = c.convert(file);
        await vi.advanceTimersByTimeAsync(4999);
        expect(FakeWorker.made[0]!.terminated).toBe(false);
        await vi.advanceTimersByTimeAsync(1);
        const answer = await slow;
        expect(answer.ok).toBe(false);
        expect(answer.problems).toEqual([
            { severity: 'error', code: 'converter_too_slow', args: { seconds: 5 } },
        ]);
        expect(FakeWorker.made[0]!.terminated).toBe(true);
        expect((await c.convert(file)).ok).toBe(true);
        expect(FakeWorker.made).toHaveLength(2);
    });

    it.each([
        ['memory', 'converter_out_of_memory'],
        ['depth', 'nested_too_deep'],
        ['crash', 'converter_crashed'],
    ] as const)('replaces a worker that failed with "%s"', async (failure, code) => {
        const c = converter((_, worker) =>
            worker === FakeWorker.made[0] ? { type: 'failed', failure, message: 'why' } : done(),
        );
        const answer = await c.convert(file);
        expect(answer.problems).toEqual([{ severity: 'error', code, args: {}, original: 'why' }]);
        expect(FakeWorker.made[0]!.terminated).toBe(true);
        expect((await c.convert(file)).ok).toBe(true);
    });

    it('replaces a worker that died', async () => {
        const c = converter((_, worker) => {
            if (worker !== FakeWorker.made[0]) return done();
            queueMicrotask(() => worker.onerror?.({ preventDefault: () => {}, message: 'gone' }));
            return null;
        });
        expect(await c.readWorkbook(file)).toEqual({
            workbook: null,
            problems: [{ severity: 'error', code: 'converter_crashed', args: {}, original: 'Error: gone' }],
        });
        expect((await c.convert(file)).ok).toBe(true);
    });

    it('gives back the memory of a very large form', async () => {
        const c = converter(() => done(300 * 1024 * 1024));
        await c.convert(file);
        expect(FakeWorker.made[0]!.terminated).toBe(true);
        await c.convert(file);
        expect(FakeWorker.made).toHaveLength(2);
    });

    it('says why it cannot be loaded, and tries again when asked again', async () => {
        const c = converter(() => done(), { loaded: { type: 'failed', failure: 'network', message: '' } });
        await expect(c.load()).rejects.toMatchObject({ name: 'ConverterLoadError', code: 'network' });
        await expect(c.convert(file)).rejects.toBeInstanceOf(ConverterLoadError);
        expect(FakeWorker.made).toHaveLength(2);
        expect(FakeWorker.made.every((worker) => worker.terminated)).toBe(true);
    });

    it('cannot be used after close()', async () => {
        const c = converter(() => null);
        const waiting = c.convert(file);
        await vi.waitFor(() => expect(FakeWorker.made[0]?.jobs).toHaveLength(1));
        c.close();
        await expect(waiting).rejects.toMatchObject({ code: 'crash' });
        await expect(c.convert(file)).rejects.toBeInstanceOf(ConverterLoadError);
        expect(FakeWorker.made).toHaveLength(1);
    });

    it('takes a workbook that a page is watching', async () => {
        const inner: Workbook = {
            schema: WORKBOOK_SCHEMA,
            sheets: [{ name: 'survey', role: 'survey', columns: [], rows: [] }],
        };
        // A Vue proxy cannot be cloned; a plain copy of it can.
        const watched = new Proxy(inner, {});
        const c = converter((job) =>
            job.op === 'writeFile'
                ? {
                      type: 'done',
                      answer: { problems: [{ severity: 'error', code: 'workbook_invalid', args: {} }] },
                      memory: 0,
                  }
                : done(),
        );
        expect((await c.convert(watched)).ok).toBe(true);
        await expect(c.writeWorkbook(watched)).rejects.toBeInstanceOf(WorkbookError);
    });
});

describe('a server without the converter', () => {
    it('has no templates and says so', async () => {
        vi.stubGlobal('__CONVERTER__', null);
        expect(templateURL('blank-form.en.xlsx')).toBeNull();
        await expect(new XlsFormConverter().load()).rejects.toMatchObject({ code: 'not_built' });
        vi.unstubAllGlobals();
    });
});
