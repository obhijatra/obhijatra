// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type ChildProcess, spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { type AddressInfo, connect, createServer, type Server as TcpServer, type Socket } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { Transform } from 'node:stream';
import {
    type APIRequestContext,
    type Browser,
    type BrowserContext,
    type BrowserContextOptions,
    errors,
    test as base,
    expect,
    type Page,
    request,
} from '@playwright/test';
import type { Me, Person, PersonNew, ProjectOut, Routes } from '../../src/lib/api/types.gen';
import { isHint } from '../hints';

export { expect };

/** An address on this computer that nobody uses yet. */
export const freePort = () =>
    new Promise<string>((done) => {
        const s = createServer().listen(0, '127.0.0.1', () => {
            const { port } = s.address() as AddressInfo;
            s.close(() => done(`127.0.0.1:${port}`));
        });
    });

/** A server of its own, with an empty database in a temporary folder. */
export class Server {
    log = '';

    private constructor(
        private readonly program: ChildProcess,
        private readonly folder: string,
        public url: string,
    ) {}

    /**
     * With a folder, `data` and `keys.json` are in it already, for example from a backup. By default it is behind
     * a proxy: that lets every test come from an address of its own, so that the limits for one address are not
     * shared between them.
     */
    static async start(
        folder = mkdtempSync(join(tmpdir(), 'obhijatra-site-')),
        how = ['--listen', '127.0.0.1:0', '--behind-proxy'],
    ): Promise<Server> {
        const program = spawn(
            process.env.OBHIJATRA_E2E_SERVER!,
            ['serve', ...how, '--data', join(folder, 'data'), '--keys', join(folder, 'keys.json')],
            { stdio: ['ignore', 'ignore', 'pipe'] },
        );
        const server = new Server(program, folder, '');
        program.stderr!.setEncoding('utf8').on('data', (text: string) => (server.log += text));
        server.url = await server.said(/ready address=(\S+)/);
        return server;
    }

    /** Waits until the server has written this in its log, and gives the first group. */
    async said(what: RegExp): Promise<string> {
        for (let i = 0; i < 400; i++) {
            const found = what.exec(this.log);
            if (found) return found[1]!;
            if (this.program.exitCode !== null) break;
            await new Promise((r) => setTimeout(r, 50));
        }
        throw new Error(`The server did not say ${what}:\n${this.log}`);
    }

    setupCode = () => this.said(/code=([A-Z0-9]{5}-[A-Z0-9]{5})/);

    /** Sets it up, with OWNER as its owner. */
    async setUp(): Promise<void> {
        const http = await visitor(this);
        const code = await this.setupCode();
        await send(http, 'POST /api/v1/setup', {
            body: { ...OWNER, code, organisation: SITE, language: 'en' },
        });
        await http.dispose();
    }

    async stop(): Promise<void> {
        if (this.program.exitCode !== null) return; // the test has stopped it itself
        const gone = new Promise((r) => this.program.once('exit', r));
        this.program.kill('SIGTERM');
        await gone;
        rmSync(this.folder, { recursive: true, force: true });
    }
}

type In<K extends keyof Routes> = {
    path?: Record<string, string>;
    body?: Routes[K]['in'];
};

/** What is saved together with everything that a page saw of it. */
type Whole = {
    [K in keyof Routes]: K extends `PUT ${string}`
        ? Routes[K]['in'] extends { revision: string }
            ? K
            : never
        : never;
}[keyof Routes];

let visitors = 0;
/**
 * An address nobody else in this run has. It is one of this computer, because a server behind a
 * proxy lets others in only over https.
 */
export const address = () => {
    visitors++;
    return `127.${1 + (Number(process.env.TEST_WORKER_INDEX ?? 0) % 250)}.${visitors >> 8}.${visitors & 255}`;
};

/** Somebody signed in, who talks to the server without a browser. */
export class Someone {
    constructor(
        readonly site: Server,
        readonly http: APIRequestContext,
        readonly email: string,
        readonly password: string,
        public me: Me,
    ) {}

    static async enter(site: Server, email: string, password: string, code?: string): Promise<Someone> {
        const http = await visitor(site);
        const me = await send(http, 'POST /api/v1/login', {
            body: { email, password, ...(code && { code }) },
        });
        return new Someone(site, http, email, password, me);
    }

    call<K extends keyof Routes>(route: K, input: In<K> = {}): Promise<Routes[K]['out']> {
        return send(this.http, route, input);
    }

    /** Saves a whole thing, as a page does that was opened just now. */
    async put<K extends Whole>(
        route: K,
        { path = {}, body }: { path?: Record<string, string>; body: Omit<Routes[K]['in'], 'revision'> },
    ): Promise<Routes[K]['out']> {
        const get = route.replace('PUT', 'GET').replace('/encryption', '') as 'GET /api/v1/forms/{form}';
        const { revision } = await this.call(get, { path });
        return this.call(route, { path, body: { ...body, revision } as Routes[K]['in'] });
    }

    project(name: string, more: { description?: string; colour?: string } = {}): Promise<ProjectOut> {
        return this.call('POST /api/v1/projects', {
            body: { name, description: '', colour: 'teal', ...more },
        });
    }

    /** Adds a person to the site or, with `project`, to its team, without a password. */
    person(person: Partial<PersonNew> & { name: string }, project?: string): Promise<Person> {
        const body: PersonNew = { email: '', language: 'en', properties: {}, roles: [], ...person };
        return project
            ? this.call('POST /api/v1/projects/{project}/team', { path: { project }, body })
            : this.call('POST /api/v1/people', { body });
    }

    /** Adds a person and signs them in with a password of their own. */
    async colleague(person: Partial<PersonNew> & { name: string }, project?: string): Promise<Someone> {
        const email =
            person.email ?? `${person.name.toLowerCase().replace(/\W+/g, '.')}.${++visitors}@example.org`;
        const made = await this.person({ ...person, email }, project);
        const link = await this.call('POST /api/v1/people/{person}/link', {
            path: { person: made.id },
            body: {},
        });
        const http = await visitor(this.site);
        const me = await send(http, 'POST /api/v1/invitation/accept', {
            body: { token: link.url.split('#')[1]!, password: PASSWORD },
        });
        return new Someone(this.site, http, email, PASSWORD, me);
    }
}

const visitor = (site: Server) =>
    request.newContext({
        baseURL: site.url,
        // Only a server in an office without internet encrypts here, with a certificate of its own.
        ignoreHTTPSErrors: true,
        extraHTTPHeaders: { 'X-Obhijatra': '1', 'X-Forwarded-For': address() },
    });

async function send<K extends keyof Routes>(
    http: APIRequestContext,
    route: K,
    { path = {}, body }: In<K>,
): Promise<Routes[K]['out']> {
    const [method, pattern] = route.split(' ') as [string, string];
    const url = pattern.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(path[name]!));
    const go = () => http.fetch(url, { method, ...(body !== undefined && { data: body as object }) });
    let res = await go();
    // Tests are quicker than people, and the server slows everybody down who is too quick.
    for (let i = 0; i < 20 && res.status() === 429; i++) {
        await new Promise((r) => setTimeout(r, 500));
        res = await go();
    }
    if (!res.ok()) throw new Error(`${route}: ${res.status()} ${await res.text()}`);
    return (res.status() === 204 ? undefined : await res.json()) as Routes[K]['out'];
}

export const PASSWORD = 'river boat lantern 47';
export const OWNER = { name: 'Selina Parvin', email: 'selina@example.org', password: PASSWORD };
export const SITE = 'Gaibandha field office';

export const SIZES = {
    phone: { width: 360, height: 800 },
    tablet: { width: 768, height: 1024 },
    desktop: { width: 1440, height: 900 },
};

export interface Look {
    size?: keyof typeof SIZES;
    scheme?: 'light' | 'dark' | 'light-hc' | 'dark-hc';
    language?: 'en' | 'bn';
    text?: number;
    /**
     * The test answers for the server with page.route(). WebKit hands it no request of a page that has a service
     * worker, so there such a page gets none.
     */
    routed?: boolean;
}

/**
 * Problems reported in the browser's console because the test provokes them. The second is axe, which
 * reads the style sheets again and cannot while the connection is cut. The others are Firefox: when a page
 * is left while its fonts are on their way, about how Pyodide was compiled, about a damaged form that a
 * test hands in, about a damaged record and a cut download, although the page deals with both, and about
 * scripts that it stops fetching when somebody goes to another page. The last is Playwright, see "routed" above.
 */
const expected = new RegExp(
    [
        'Failed to load resource',
        "^Couldn't load preload assets",
        'downloadable font: download failed',
        'Loading failed for the module with source',
        "WebAssembly exception handling 'try' instruction",
        'XML Parsing Error',
        'ReadableStream: .Error: invalid tag',
        'Error: pyodide.asm.wasm.gz: TypeError: NetworkError',
        '^Service Worker registration blocked by Playwright',
    ].join('|'),
);

/**
 * One browser's way to the server, which can be cut. A browser at the end of it keeps the files it has
 * fetched, as at home. The others are like private windows, and in WebKit those keep nothing.
 */
export class Line {
    private readonly ends = new Set<Socket>();
    /** The answers of the server, and where they go. */
    private readonly answers = new Map<Transform, Socket>();
    private isCut = false;
    private isDeaf = false;
    private isMute = false;

    private constructor(
        private readonly line: TcpServer,
        /** Where the browser keeps its files. */
        readonly folder: string,
    ) {}

    static async to(site: Server): Promise<Line> {
        const { port } = new URL(site.url);
        const line = new Line(
            createServer((near) => line.join(near, connect(Number(port), '127.0.0.1'))),
            mkdtempSync(join(tmpdir(), 'obhijatra-browser-')),
        );
        await new Promise<void>((done) => line.line.listen(0, '127.0.0.1', done));
        return line;
    }

    /** Under the same name as the server's own address, because cookies go by that. */
    get url(): string {
        return `http://localhost:${(this.line.address() as AddressInfo).port}`;
    }

    private join(near: Socket, far: Socket): void {
        for (const [end, other] of [
            [near, far],
            [far, near],
        ] as const) {
            this.ends.add(end);
            end.on('error', () => other.destroy());
            end.on('close', () => this.ends.delete(end) && other.destroy());
        }
        if (this.isCut) return void near.destroy();
        const back = new Transform({
            transform: (piece, _, go) => {
                if (this.isDeaf) setTimeout(() => near.destroy(), 300);
                else go(null, piece);
            },
        });
        near.pipe(far).pipe(back);
        this.answers.set(back, near);
        far.on('close', () => this.answers.delete(back));
        if (this.isMute) back.resume();
        else back.pipe(near);
    }

    /** From now on everything reaches the server, and a connection breaks at its first answer. */
    deafen(): void {
        this.isDeaf = true;
    }

    /** From now on no answer arrives, while the server still hears everything: so a weak network fades. */
    mute(): void {
        this.isMute = true;
        for (const [back, near] of this.answers) back.unpipe(near).resume();
    }

    cut(): void {
        this.isCut = true;
        for (const end of this.ends) end.destroy();
    }

    mend(): void {
        // A connection from which something is missing is of no use any more.
        if (this.isMute) for (const end of this.ends) end.destroy();
        this.isCut = this.isDeaf = this.isMute = false;
    }

    close(): void {
        this.cut();
        this.line.close();
        rmSync(this.folder, { recursive: true, force: true });
    }
}

export async function openPage(browser: Browser, site: Server | Line, who: Someone | null, look: Look = {}) {
    const { size = 'desktop', scheme = 'light', language = 'en', text = 100, routed = false } = look;
    const phone = size === 'phone';
    // Firefox cannot pretend to be a phone, and only Chromium asks before a page reads the clipboard.
    const kind = browser.browserType().name();
    const options = {
        baseURL: site.url,
        viewport: SIZES[size],
        isMobile: phone && kind !== 'firefox',
        hasTouch: phone,
        reducedMotion: 'reduce' as const,
        serviceWorkers: kind === 'webkit' && routed ? 'block' : 'allow',
        permissions: kind === 'chromium' ? ['clipboard-read', 'clipboard-write'] : [],
        extraHTTPHeaders: { 'X-Forwarded-For': address() },
    } satisfies BrowserContextOptions;
    const context =
        site instanceof Line
            ? await browser.browserType().launchPersistentContext(site.folder, options)
            : await browser.newContext(options);
    if (who) await context.addCookies((await who.http.storageState()).cookies);
    // The language of an account goes before the one a browser remembers.
    if (who && who.me.language !== language) {
        const { name } = who.me;
        who.me = await who.call('PATCH /api/v1/me', { body: { name, language } });
    }
    await context.addInitScript(
        ([appearance, l]) => {
            // Only at the start: afterwards it is what the person has chosen on the page.
            if (localStorage.getItem('obhijatra.appearance')) return;
            localStorage.setItem('obhijatra.appearance', appearance);
            localStorage.setItem('obhijatra.language', l);
        },
        [
            JSON.stringify({
                scheme: scheme.startsWith('dark') ? 'dark' : 'light',
                contrast: scheme.endsWith('hc') ? 'high' : 'normal',
                text,
            }),
            language,
        ] as const,
    );
    if (kind === 'firefox') await context.addInitScript(errorsInWords);
    if (kind !== 'chromium') openPatiently(context);
    const page = await context.newPage();
    const cutOff = cutOffIn(page, kind, new URL(site.url).host);
    page.on('pageerror', (e) => {
        if (!cutOff(e.message)) expect(e.message, 'an error on the page').toBe('');
    });
    page.on('console', (m) => {
        if (m.type() !== 'error' && m.type() !== 'warning') return;
        if (!expected.test(m.text()) && !isHint(m.text()) && !cutOff(m.text()))
            expect(m.text(), 'said in the console').toBe('');
    });
    return page;
}

/**
 * When a test opens another address while a page still fetches something, the browser cuts that off. Firefox lets the
 * page, or itself for its service worker, report one of its files in the moment before it is gone. WebKit reports any
 * request, such as the stream of a live session, as an error of the page. That is harmless, but only while the test
 * goes elsewhere. The same words about something of the new page pass as well until it has loaded; Chromium reports
 * those. WebKit says the same of a request to another website that is not allowed, so there only the server's own
 * address passes.
 */
function cutOffIn(page: Page, kind: string, host: string): (text: string) => boolean {
    const lost = (t: string) =>
        /^TypeError: error loading dynamically imported module|^Error: Unable to preload CSS for /.test(t);
    const words = {
        firefox: (t: string) =>
            lost(t) ||
            (t.startsWith(`[JavaScript Error: "Failed to load ‘http://${host}/assets/`) &&
                t.includes('. A ServiceWorker intercepted the request')),
        webkit: (t: string) =>
            lost(t) || (t.startsWith(`/${host}/`) && t.endsWith(' due to access control checks.')),
    }[kind];
    if (!words) return () => false;
    let leaving = false;
    const { goto, reload } = page;
    const over = () => void (leaving = false);
    page.goto = (...a) => ((leaving = true), goto.apply(page, a).finally(over));
    page.reload = (...a) => ((leaving = true), reload.apply(page, a).finally(over));
    return (text) => leaving && words(text);
}

/** Of an error that a page writes in the console of Firefox, Playwright tells only "Error". This gives its text. */
function errorsInWords(): void {
    const say = console.error.bind(console);
    const words = (e: unknown) =>
        e && typeof e === 'object' && 'message' in e ? `${(e as Error).name}: ${String(e.message)}` : e;
    console.error = (...all: unknown[]) => say(...all.map(words));
}

/**
 * The first page of a new tab moves Firefox to another process, and Playwright now and then misses
 * that it has arrived and waits for ever. So a tab begins with a small page, and one that hangs is
 * thrown away. Later pages of the same tab arrive. WebKit on Linux needs the same: about one new tab in 300
 * never sends its first request, and nothing reaches the server.
 */
function openPatiently(context: BrowserContext): void {
    const newPage = context.newPage.bind(context);
    context.newPage = async () => {
        // Three times at most: without a connection, which some tests are about, none ever arrives.
        for (let tries = 1; ; tries++) {
            const page = await newPage();
            const arrived = await page.goto('/collect/icons/icon.svg', { timeout: 5_000 }).then(
                () => true,
                () => false,
            );
            if (arrived || tries === 3) return page;
            await page.close();
        }
    };
}

interface Fixtures {
    /** Opens a browser for somebody, or for a stranger. It is closed when the test ends. */
    open: (who: Someone | null, address: string, look?: Look, on?: Server | Line) => Promise<Page>;
    /** The owner of the server, freshly signed in. */
    owner: Someone;
    /** One more server, for this test alone. Nobody has set it up. */
    fresh: Server;
}

export const test = base.extend<Fixtures, { site: Server }>({
    site: [
        // eslint-disable-next-line no-empty-pattern
        async ({}, use) => {
            const site = await Server.start();
            await site.setUp();
            await use(site);
            await site.stop();
        },
        { scope: 'worker' },
    ],
    owner: async ({ site }, use) => {
        const owner = await Someone.enter(site, OWNER.email, OWNER.password);
        await use(owner);
        // The tests after this one meet the same account.
        const { name, language } = owner.me;
        if (language !== 'en') await owner.call('PATCH /api/v1/me', { body: { name, language: 'en' } });
        await owner.http.dispose();
    },
    // eslint-disable-next-line no-empty-pattern
    fresh: async ({}, use) => {
        const server = await Server.start();
        await use(server);
        await server.stop();
    },
    open: async ({ browser, site }, use) => {
        const pages: Page[] = [];
        const more: Browser[] = [];
        const webkit = browser.browserType().name() === 'webkit';
        await use(async (who, at, look, on = site) => {
            let page = await openPage(browser, on, who, look);
            try {
                await page.goto(at, webkit ? { timeout: 30_000 } : {});
            } catch (e) {
                // WebKit on Linux now and then never sends the first request of a new tab, about once in
                // 300 tabs. A server that answers somebody else is not to blame, and another browser goes on.
                if (!webkit || !(e instanceof errors.TimeoutError)) throw e;
                const answer = await fetch(new URL(at, on.url), { signal: AbortSignal.timeout(5_000) });
                if (!answer.ok) throw e;
                console.log(`WebKit did not ask for ${at}; another one is started`);
                void page
                    .context()
                    .close()
                    .catch(() => undefined);
                const another = await browser.browserType().launch();
                more.push(another);
                page = await openPage(another, on, who, look);
                await page.goto(at);
            }
            pages.push(page);
            await page.locator('h1').first().waitFor();
            await page.evaluate(() => document.fonts.ready);
            return page;
        });
        for (const page of pages) await page.context().close();
        for (const another of more) await another.close();
    },
});

/**
 * The server asks for the password when it was typed more than ten minutes ago. No test waits that
 * long, so the first answer to the next such request is given here in its place, word for word.
 */
export const askForPassword = (page: Page, address: string) =>
    page.route(
        address,
        (route) =>
            route.fulfill({
                status: 403,
                contentType: 'application/problem+json',
                body: JSON.stringify({ status: 403, code: 'confirm_password' }),
            }),
        { times: 1 },
    );

/** Signs somebody out in every browser, as they can do it from another computer. */
export async function signOutEverywhere(who: Someone): Promise<void> {
    const elsewhere = await Someone.enter(who.site, who.email, who.password);
    await elsewhere.call('DELETE /api/v1/me/sessions/{session}', { path: { session: 'others' } });
    await elsewhere.call('POST /api/v1/logout');
    await elsewhere.http.dispose();
}

/** Signs in again in the window that asks for it, on the page where the person is. */
export async function signInAgain(page: Page): Promise<void> {
    const dialog = page.getByRole('dialog', { name: 'Sign in again' });
    await dialog.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await dialog.getByRole('button', { name: 'Sign in' }).click();
    await expect(dialog).toBeHidden();
}

/**
 * What was copied, pasted into a tab beside the page: the way of a person, because Safari does not let a
 * page read the clipboard by itself.
 */
export async function copied(page: Page): Promise<string> {
    const at = '/fonts/OFL-1.1.txt';
    const webkit = page.context().browser()?.browserType().name() === 'webkit';
    let beside = await page.context().newPage();
    try {
        await beside.goto(at, webkit ? { timeout: 10_000 } : {});
    } catch (e) {
        // As in open(): now and then WebKit never sends the first request of a new tab.
        if (!webkit || !(e instanceof errors.TimeoutError)) throw e;
        beside = await page.context().newPage();
        await beside.goto(at);
    }
    await beside.evaluate(() => document.body.append(document.createElement('textarea')));
    const field = beside.locator('textarea');
    await field.press('ControlOrMeta+V');
    const text = await field.inputValue();
    await beside.close();
    return text;
}

/** How far the page can be scrolled sideways, which nobody should have to do. */
export const sideways = (page: Page) =>
    page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
