// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Bundle, Failure, Job, Request, Response } from './protocol';
import type { WriteAnswer } from './runtime';
import type {
    ConvertOptions,
    ConvertResult,
    LoadProgress,
    MessageArguments,
    Problem,
    ReadResult,
    Workbook,
} from './types';

/** Written in by vite.config.ts from the converter's last build; null when there was none. */
declare const __CONVERTER__: { folder: string; files: Record<string, number> } | null;

const TIME_LIMIT = 60_000;
// Python's memory only ever grows. After a very large form a fresh worker gives it back.
const MEMORY_TO_KEEP = 256 * 1024 * 1024;

export type LoadFailure = 'not_built' | 'network' | 'browser' | 'crash';

/** The converter could not be started. The code names the sentence "converter.load.<code>". */
export class ConverterLoadError extends Error {
    override readonly name = 'ConverterLoadError';

    constructor(
        readonly code: LoadFailure,
        detail = '',
    ) {
        super(detail ? `${code}: ${detail}` : code);
    }
}

/** A workbook that cannot be written as a file. */
export class WorkbookError extends Error {
    override readonly name = 'WorkbookError';

    constructor(readonly problems: Problem[]) {
        super(problems.map((problem) => problem.code).join(', '));
    }
}

export interface ConverterSettings {
    /** The most time one file may take, in milliseconds. Loading does not count. */
    timeLimit?: number;
    /** For tests: other files and another worker. */
    bundle?: Bundle;
    createWorker?: () => Worker;
}

/** The spreadsheets that beginners start from, made by converter/python/templates.py. */
export type Template =
    'blank-form.en.xlsx' | 'blank-form.bn.xlsx' | 'household-visit.xlsx' | 'question-types.xlsx';

/** Where a template can be downloaded; null when the converter is not installed on this server. */
export function templateURL(template: Template): string | null {
    const bundle = shippedBundle();
    return bundle && bundle.base + template;
}

/** A small form for each type of question, made by converter/python/examples.py. */
export interface Examples {
    /** The headers of the sheets "survey" and "choices" that the rows below belong to. */
    columns: string[];
    choiceColumns: string[];
    examples: { id: string; rows: string[][]; choices: string[][]; xform: string }[];
}

/** Fetches the examples; null when the converter is not installed on this server. */
export async function loadExamples(signal?: AbortSignal): Promise<Examples | null> {
    const bundle = shippedBundle();
    if (!bundle) return null;
    const response = await fetch(`${bundle.base}examples.json`, signal ? { signal } : {});
    if (!response.ok) throw new ConverterLoadError('network', `examples.json: ${response.status}`);
    return (await response.json()) as Examples;
}

interface Waiting {
    resolve(answer: Response): void;
    reject(error: Error): void;
}

type Input = Blob | ArrayBuffer | Uint8Array;

/**
 * Converts spreadsheets to XForms in a web worker, so that the page stays quick.
 *
 * The files (about 9 MB, once) are fetched at the first use or by load(). One job runs at a time,
 * the others wait. A worker that crashes or takes too long is replaced for the next job.
 */
export class XlsFormConverter {
    private worker: Worker | undefined;
    private loading: Promise<void> | undefined;
    private queue: Promise<unknown> = Promise.resolve();
    private readonly waiting = new Map<number, Waiting>();
    private readonly listeners = new Set<(progress: LoadProgress) => void>();
    private progress: LoadProgress = { phase: 'download', loaded: 0, total: 0 };
    private lastId = 0;
    private closed = false;
    private readonly timeLimit: number;

    constructor(private readonly settings: ConverterSettings = {}) {
        this.timeLimit = settings.timeLimit ?? TIME_LIMIT;
    }

    /**
     * Fetch and start the converter ahead of its first use.
     *
     * @throws ConverterLoadError
     */
    async load(onProgress?: (progress: LoadProgress) => void): Promise<void> {
        if (onProgress) this.listeners.add(onProgress);
        try {
            this.loading ??= this.start();
            await this.loading;
        } finally {
            if (onProgress) this.listeners.delete(onProgress);
        }
        onProgress?.({ ...this.progress, phase: 'ready' });
    }

    /**
     * Convert an .xlsx file or a workbook. A form that cannot be converted gives a result with
     * problems; only a converter that cannot be loaded gives an error.
     */
    async convert(input: Input | Workbook, options: ConvertOptions = {}): Promise<ConvertResult> {
        const settings = { today: today(), ...options };
        const isWorkbook = 'schema' in input;
        let job: Job;
        if (isWorkbook) {
            job = { op: 'convertModel', workbook: plain(input), options: settings };
        } else {
            if (typeof File !== 'undefined' && input instanceof File) settings.fileName ??= input.name;
            job = { op: 'convertFile', data: await bytesOf(input), options: settings };
        }
        const answer = await this.run<ConvertResult>(job);
        return 'problem' in answer
            ? { ...EMPTY_RESULT, problems: [answer.problem], workbook: isWorkbook ? input : null }
            : answer;
    }

    /** Read an .xlsx file into the workbook model. */
    async readWorkbook(input: Input, fileName?: string): Promise<ReadResult> {
        const name =
            fileName ?? (typeof File !== 'undefined' && input instanceof File ? input.name : undefined);
        const data = await bytesOf(input);
        const answer = await this.run<ReadResult>({
            op: 'readFile',
            data,
            ...(name ? { fileName: name } : {}),
        });
        return 'problem' in answer ? { workbook: null, problems: [answer.problem] } : answer;
    }

    /**
     * Write a workbook as an .xlsx file.
     *
     * @throws WorkbookError when the workbook breaks a rule, such as two sheets with one name
     */
    async writeWorkbook(workbook: Workbook): Promise<Uint8Array> {
        const answer = await this.run<WriteAnswer>({ op: 'writeFile', workbook: plain(workbook) });
        if ('problem' in answer) throw new WorkbookError([answer.problem]);
        if ('problems' in answer) throw new WorkbookError(answer.problems);
        return answer.bytes;
    }

    /** Stop the worker and give its memory back. */
    close(): void {
        this.closed = true;
        this.stop(new ConverterLoadError('crash', 'closed'));
    }

    private run<Answer>(job: Job): Promise<Answer | { problem: Problem }> {
        const result = this.queue.then(() => this.runNow<Answer>(job));
        // The next job starts whether or not this one worked.
        this.queue = result.catch(() => {});
        return result;
    }

    private async runNow<Answer>(job: Job): Promise<Answer | { problem: Problem }> {
        await this.load();
        const timer = { id: undefined as ReturnType<typeof setTimeout> | undefined };
        const outOfTime = new Promise<'slow'>((resolve) => {
            timer.id = setTimeout(() => resolve('slow'), this.timeLimit);
        });
        try {
            const answer = await Promise.race([this.ask({ job }), outOfTime]);
            if (answer === 'slow') {
                this.stop();
                return {
                    problem: problem('converter_too_slow', { seconds: Math.round(this.timeLimit / 1000) }),
                };
            }
            if (answer.type === 'done') {
                if (answer.memory > MEMORY_TO_KEEP) this.stop();
                return answer.answer as Answer;
            }
            // After running out of memory or stack, Python is in no state to go on.
            this.stop();
            const failed = answer.type === 'failed' ? answer : undefined;
            const code = PROBLEM_OF[failed?.failure ?? 'crash'];
            return { problem: { ...problem(code, {}), original: failed?.message ?? '' } };
        } catch (error) {
            if (this.closed) throw error;
            this.stop();
            return { problem: { ...problem('converter_crashed', {}), original: String(error) } };
        } finally {
            clearTimeout(timer.id);
        }
    }

    private async start(): Promise<void> {
        if (this.closed) throw new ConverterLoadError('crash', 'closed');
        const bundle = this.settings.bundle ?? shippedBundle();
        if (!bundle) throw new ConverterLoadError('not_built');
        try {
            this.worker = (this.settings.createWorker ?? createWorker)();
            this.worker.onmessage = (event: MessageEvent<Response>) => this.receive(event.data);
            this.worker.onerror = (event) => {
                event.preventDefault();
                this.stop(new Error(event.message || 'The worker stopped'));
            };
            const answer = await this.ask({ bundle });
            if (answer.type === 'loaded') return;
            const failed = answer.type === 'failed' ? answer : undefined;
            const kind = failed?.failure;
            throw new ConverterLoadError(
                kind === 'network' || kind === 'browser' ? kind : 'crash',
                failed?.message,
            );
        } catch (error) {
            // The next call tries again from the beginning.
            this.stop();
            throw error instanceof ConverterLoadError
                ? error
                : new ConverterLoadError('crash', String(error));
        }
    }

    private ask(request: { bundle: Bundle } | { job: Job }): Promise<Response> {
        const id = ++this.lastId;
        return new Promise((resolve, reject) => {
            if (!this.worker) {
                reject(new Error('The worker stopped'));
                return;
            }
            this.waiting.set(id, { resolve, reject });
            this.worker.postMessage({ id, ...request } satisfies Request);
        });
    }

    private receive(message: Response): void {
        if (message.type === 'progress') {
            this.progress = message.progress;
            for (const listener of this.listeners) listener(message.progress);
            return;
        }
        this.waiting.get(message.id)?.resolve(message);
        this.waiting.delete(message.id);
    }

    private stop(reason: Error = new Error('The worker was replaced')): void {
        this.worker?.terminate();
        this.worker = undefined;
        this.loading = undefined;
        for (const { reject } of this.waiting.values()) reject(reason);
        this.waiting.clear();
    }
}

const PROBLEM_OF: Record<Failure, string> = {
    memory: 'converter_out_of_memory',
    depth: 'nested_too_deep',
    network: 'converter_crashed',
    browser: 'converter_crashed',
    crash: 'converter_crashed',
};

const EMPTY_RESULT: ConvertResult = {
    ok: false,
    xform: null,
    problems: [],
    warnings: [],
    workbook: null,
    settings: null,
    expectedFiles: [],
    languages: [],
    dialect: 'odk',
    changes: [],
};

function problem(code: string, args: MessageArguments): Problem {
    return { severity: 'error', code, args };
}

function shippedBundle(): Bundle | null {
    if (typeof __CONVERTER__ === 'undefined' || !__CONVERTER__) return null;
    return { base: `${location.origin}/tools/${__CONVERTER__.folder}/`, files: __CONVERTER__.files };
}

/** Where the terms of the programs in the converter are, if this website has a converter. */
export function licencesURL(): string | null {
    const bundle = shippedBundle();
    return bundle && `${bundle.base}licences.txt`;
}

function createWorker(): Worker {
    return new Worker(new URL('./worker.ts', import.meta.url), { type: 'module', name: 'converter' });
}

async function bytesOf(input: Input): Promise<Uint8Array> {
    if (input instanceof Uint8Array) return input;
    return new Uint8Array(input instanceof ArrayBuffer ? input : await input.arrayBuffer());
}

/** A copy without Vue's proxies, which cannot be sent to a worker. */
function plain(workbook: Workbook): Workbook {
    return JSON.parse(JSON.stringify(workbook)) as Workbook;
}

function today(): string {
    const now = new Date();
    const two = (value: number) => String(value).padStart(2, '0');
    return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`;
}
