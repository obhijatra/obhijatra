// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What the page says to the server (contracts/public-v1.md). Nothing here knows about the screen.

export interface FormFile {
    readonly name: string;
    readonly type?: string;
    readonly sha256?: string;
    readonly size?: number;
    /** The rows of a shared list. They change, so they have no fingerprint. */
    readonly list?: boolean;
}

export interface LinkedForm {
    readonly name: string;
    readonly xml_form_id: string;
    readonly version_id: string;
    readonly version: string;
    readonly xform: { readonly sha256: string; readonly size: number };
    readonly files: readonly FormFile[];
}

export interface Seal {
    readonly mode: 'sealed' | 'e2ee';
    readonly recipients: readonly string[];
}

export interface Sum {
    readonly a: number;
    readonly b: number;
    readonly ticket: string;
}

export interface Opening {
    readonly site: string;
    readonly mode: 'open' | 'once' | 'person';
    readonly title: string;
    readonly intro: string;
    readonly thanks: string;
    readonly follow: string;
    readonly closes_at: number;
    readonly keep_drafts: boolean;
    readonly answered: boolean;
    readonly form?: LinkedForm;
    readonly seal?: Seal;
    readonly limits: { readonly file: number; readonly record: number };
    readonly prefill: Readonly<Record<string, string>>;
    readonly pass: string;
    readonly sum: Sum | null;
}

export interface RecordToSend {
    readonly instance: string;
    readonly version_id: string;
    readonly mode: string;
    readonly content: string;
    readonly files: readonly string[];
    readonly finished_ago: number;
}

/** What goes with a `code` of the server. */
interface More {
    readonly opens_at?: number;
    /** The link is closed, but whoever has begun in time may still send, until `until` if that is known. */
    readonly begun?: boolean;
    readonly until?: number;
    readonly sum?: Sum;
    readonly files?: readonly number[];
}

/** Why something did not work: what the server said, or `no_connection` when it was not reached. */
export class Refusal extends Error {
    constructor(
        readonly code: string,
        readonly status = 0,
        /** So many milliseconds later it makes sense to try again. */
        readonly wait = 0,
        readonly more: More = {},
    ) {
        super(code);
        this.name = 'Refusal';
    }

    /** Whether the same can work a little later without anybody doing something. */
    get passes(): boolean {
        return this.status === 0 || this.status === 429 || this.status >= 500 || this.status === 408;
    }
}

/** What no server has said is a fault of this page or of its browser; doing it again may help. */
export const refusalOf = (e: unknown): Refusal => (e instanceof Refusal ? e : new Refusal('unknown', 500));

function problemOf(status: number, text: string, after: string | null): Refusal {
    let code = status >= 500 ? 'busy' : 'internal';
    let more: More = {};
    try {
        const p = JSON.parse(text) as More & { code?: string };
        if (typeof p.code === 'string') ({ code } = p as { code: string });
        more = p;
    } catch {
        // Something between the server and this page has answered.
    }
    return new Refusal(code, status, Math.max(0, Number(after) || 0) * 1000, more);
}

/** Without a word from the server for so long, the connection counts as broken. */
const PATIENCE = 30_000;
/** Opening a large record and writing it down can take the server two minutes. */
const FOR_A_RECORD = 150_000;

/** What happens to something on its way. */
export interface Way {
    /** Stops it, as long as it has not left. */
    readonly stop?: AbortSignal;
    /** So many bytes have left. */
    onProgress?(sent: number): void;
    /** All of it has left: the server may have it, even if no answer comes. */
    onLeft?(): void;
    /** The number of the record to which a file belongs. The server keeps its files for as long as more of them come. */
    readonly record?: string;
    /** So many bytes of files the same record brings after this one. The server begins only what has room as a whole. */
    readonly rest?: number;
}

/** One link, as the server knows it. */
export class Server {
    constructor(private readonly token: string) {}

    opening = async (patience = PATIENCE): Promise<Opening> =>
        (await (await this.ask('form', {}, patience)).json()) as Opening;

    async solve(ticket: string, answer: number): Promise<string> {
        const res = await this.ask('pass', this.json({ ticket, answer }));
        return ((await res.json()) as { pass: string }).pass;
    }

    /** The form itself, a picture, a table or the rows of a shared list. */
    async file(f: FormFile | LinkedForm['xform']): Promise<Blob> {
        const path = 'list' in f && f.list ? `lists/${encodeURIComponent(f.name)}` : `files/${f.sha256}`;
        const res = await this.ask(path, {}, 0);
        const reader = res.body!.getReader();
        const pieces: Uint8Array<ArrayBuffer>[] = [];
        // However large the file and slow the line: only silence ends it.
        for (;;) {
            const silence = new Promise<never>((_, late) => setTimeout(late, PATIENCE));
            try {
                const { done, value } = await Promise.race([reader.read(), silence]);
                if (done) return new Blob(pieces, { type: res.headers.get('Content-Type') ?? '' });
                pieces.push(value);
            } catch {
                void reader.cancel().catch(() => {});
                throw new Refusal('no_connection');
            }
        }
    }

    async record(r: RecordToSend, pass: string, way: Way = {}): Promise<'accepted' | 'duplicate' | 'held'> {
        const body = new Blob([JSON.stringify(r)], { type: 'application/json' });
        const got = await this.send('POST', 'records', pass, body, FOR_A_RECORD, way);
        return (got as { status: 'accepted' | 'duplicate' | 'held' }).status;
    }

    /** Sends a sealed file and gives its receipt. */
    async upload(sha256: string, bytes: Blob, pass: string, way: Way = {}): Promise<string> {
        const body = new Blob([bytes], { type: 'application/octet-stream' });
        const got = await this.send('PUT', `files/${sha256}`, pass, body, 2 * PATIENCE, way);
        return (got as { receipt: string }).receipt;
    }

    /**
     * Not with fetch(), which says neither how far it has come nor whether all of it has left: a slow line could not
     * be told from a broken one, and answers that never left not from those whose receipt was lost.
     */
    private send(
        method: 'POST' | 'PUT',
        path: string,
        pass: string,
        body: Blob,
        patience: number,
        { stop, onProgress, onLeft, record, rest }: Way,
    ): Promise<unknown> {
        return new Promise((done, failed) => {
            const x = new XMLHttpRequest();
            let timer: ReturnType<typeof setTimeout> | undefined;
            const end = () => x.abort();
            const within = (ms: number) => {
                clearTimeout(timer);
                timer = setTimeout(end, ms);
            };
            const left = () => {
                within(patience);
                onLeft?.();
            };
            x.open(method, `/public/v1/${path}`);
            x.setRequestHeader('Authorization', `Link ${this.token}`);
            x.setRequestHeader('Obhijatra-Pass', pass);
            if (record) x.setRequestHeader('Obhijatra-Record', record);
            if (rest) x.setRequestHeader('Obhijatra-Rest', `${rest}`);
            x.upload.addEventListener('progress', (e) => {
                within(2 * PATIENCE);
                onProgress?.(e.loaded);
                // Firefox says "load" only when the answer begins.
                if (e.loaded === e.total) left();
            });
            x.upload.addEventListener('load', left);
            x.addEventListener('loadend', () => {
                clearTimeout(timer);
                stop?.removeEventListener('abort', end);
                if (x.status === 0) return failed(new Refusal('no_connection'));
                if (x.status !== 200)
                    return failed(problemOf(x.status, x.responseText, x.getResponseHeader('Retry-After')));
                try {
                    done(JSON.parse(x.responseText));
                } catch {
                    failed(new Refusal('no_connection'));
                }
            });
            if (stop?.aborted) return failed(new Refusal('no_connection'));
            stop?.addEventListener('abort', end);
            within(2 * PATIENCE);
            x.send(body);
        });
    }

    private json = (body: object): RequestInit => ({
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
    });

    /** With a patience of 0 only the beginning of the answer has to come in time; the caller watches the rest. */
    private async ask(path: string, init: RequestInit, patience = PATIENCE): Promise<Response> {
        const abort = new AbortController();
        const timer = setTimeout(() => abort.abort(), patience || PATIENCE);
        const headers = new Headers(init.headers);
        headers.set('Authorization', `Link ${this.token}`);
        let res: Response;
        try {
            res = await fetch(`/public/v1/${path}`, {
                ...init,
                headers,
                // The server does not ask for a cookie, so it does not get one.
                credentials: 'omit',
                signal: abort.signal,
            });
            if (res.ok && !patience) return res;
            // Read here, so that an answer that breaks off is no answer.
            const text = await res.text();
            if (res.ok) return new Response(text);
            throw problemOf(res.status, text, res.headers.get('Retry-After'));
        } catch (e) {
            throw e instanceof Refusal ? e : new Refusal('no_connection');
        } finally {
            clearTimeout(timer);
        }
    }
}
