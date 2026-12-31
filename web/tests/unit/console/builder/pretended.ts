// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { withLetters } from '@/console/areas/forms/bring';
import type { Workbook } from '@/converter/types';
import type { Field, FormDraftIn, FormFileIn, FormVersionDetail } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';

// A server for the tests of saving. It keeps one form, takes a draft only from somebody who has seen the last one,
// cleans up what nothing has used for a day, writes the text of tables its own way, and loses answers when it is told to.

type Answer = Response | Promise<Response>;
interface Version {
    id: string;
    version: string;
    by: string;
    at: number;
    xform: string;
    workbook: string;
    unfinished: boolean;
    source: string | undefined;
    warnings: string[];
    files: FormFileIn[];
}

const json = (body: unknown, status = 200) =>
    new Response(status === 204 ? null : JSON.stringify(body), { status });
export const refusal = (status: number, code: string, fields = {}, detail = '') =>
    json({ code, fields, detail }, status);

/** The codes of JSON, one by one or as the two halves of a sign, and the text between them. */
const JSON_PIECES =
    /\\u[Dd][89ABab][\dA-Fa-f]{2}\\u[Dd][C-Fc-f][\dA-Fa-f]{2}|\\u[\dA-Fa-f]{4}|\\[^u]|[^\\]+|\\/g;

/**
 * Text is kept in one spelling, like everything inside: some letters can come as one sign or as two, and in XML and
 * GeoJSON also as a code (server/internal/spelling, contracts/vectors/spelling.json).
 */
export function respelt(name: string, text: string): string {
    if (name.endsWith('.xml')) return composed(withLetters(text));
    if (!name.endsWith('.geojson')) return composed(text);
    /** The piece before was a code that stayed. A mark after it stays one too. */
    let isCode = false;
    const pieces = text.replace(JSON_PIECES, (piece) => {
        const letter = /^\\u./.test(piece) ? (JSON.parse(`"${piece}"`) as string) : '';
        const stays =
            letter < '\x80' || /^\p{Cs}$/u.test(letter) || (isCode && /^[\u0300-\u036f]$/.test(letter));
        isCode = stays && piece.length > 1 && piece.startsWith('\\');
        return stays ? piece : letter;
    });
    return composed(pieces);
}

export function pretend(
    book: Workbook,
    { drafted = true, unfinished = false, schema = null as FormVersionDetail['schema'] } = {},
) {
    const blobs: string[] = [];
    /** When what is there was last used. */
    const held = new Map<string, number>();
    const keep = (text: string) => {
        if (!blobs.includes(text)) blobs.push(text);
        const sha = `sha-${blobs.indexOf(text)}`;
        held.set(sha, Date.now());
        return sha;
    };
    const blob = (sha: string | undefined) => (sha ? blobs[Number(sha.slice(4))] : undefined);
    const people: Record<string, string> = { me: 'Rahima', other: 'Karim' };
    let count = 0;
    let last = 0;
    /** An XForm of the pretended converter says in brackets how many versions it knew, and its own is the next one. */
    const versionIn = (xform: string) => {
        const made = /^form: .*?(?: \((\d+)\))?$/.exec(blob(xform)!);
        const n = made ? Number(made[1] ?? 1) + 1 : count;
        return `${made ? 20261227 : 20261226}${String(n).padStart(2, '0')}`;
    };
    const put = (
        { xform = keep('first form'), ...d }: Partial<FormDraftIn> & { workbook: string },
        by: string,
    ): Version => ({
        id: `v${++count}`,
        version: versionIn(xform),
        by,
        at: (last = Math.max(Date.now(), last + 1)),
        xform,
        workbook: d.workbook,
        unfinished: d.unfinished ?? false,
        source: d.source,
        warnings: d.converter?.warnings ?? [],
        files: d.files ?? [],
    });
    const published = [put({ workbook: keep(JSON.stringify(book)) }, 'other')];
    let draft: Version | null = drafted
        ? put({ workbook: keep(JSON.stringify(book)), unfinished }, 'other')
        : null;

    const detail = (v: Version, state: string): FormVersionDetail => ({
        version: {
            id: v.id,
            version: v.version,
            state,
            title: 'Wells',
            notes: '',
            xform: v.xform,
            xform_size: 1,
            converter: { name: 'obhijatra', version: '', warnings: v.warnings },
            saved_at: v.at,
            published_at: state === 'published' ? v.at : 0,
            published_by: state === 'published' ? people[v.by]! : '',
            ...(v.source && { source: v.source, source_name: 'wells.xlsx' }),
        },
        files: v.files.map((x) => ({ ...x, size: 1 }) as unknown as FormVersionDetail['files'][number]),
        has_workbook: !!blob(v.workbook),
        schema: state === 'published' ? schema : null,
    });
    const drafts = () =>
        draft
            ? json({
                  draft: detail(draft, 'draft'),
                  saved_by: { id: draft.by, name: people[draft.by] },
                  unfinished: draft.unfinished,
                  blocks: published.some((v) => v.version === draft!.version) ? ['version_taken'] : [],
              })
            : refusal(404, 'no_draft');

    const partsOf = (v: Pick<FormDraftIn, 'xform' | 'workbook' | 'files'>) => ({
        xform: [v.xform],
        workbook: v.workbook ? [v.workbook] : [],
        files: (v.files ?? []).flatMap((x) => x.sha256 ?? []),
    });
    function clean(): ReadonlySet<string> {
        const used = new Set(
            [draft, ...published].flatMap((v) => (v ? Object.values(partsOf(v)).flat() : [])),
        );
        for (const [sha, at] of held) if (!used.has(sha) && at < Date.now() - 86_400_000) held.delete(sha);
        return used;
    }
    /** How it refuses these files. */
    function wrongIn(d: FormDraftIn): Response | null {
        const isBad = ({ name }: FormFileIn) => !name || [...name].length > 200 || /^\.|[/\\]/.test(name);
        if (d.files?.some(isBad)) return refusal(422, 'invalid', { files: 'file_name' });
        const used = clean();
        for (const [field, all] of Object.entries(partsOf(d))) {
            const sha = all.find((x) => !held.has(x) && !used.has(x));
            const name = field === 'files' ? d.files!.find((x) => x.sha256 === sha)?.name : '';
            if (sha) return refusal(422, 'invalid', { [field]: 'upload_missing' }, name);
        }
        return null;
    }
    const stored = (x: FormFileIn): FormFileIn => {
        const text = /\.(csv|xml|geojson)$/.test(x.name) ? blob(x.sha256) : undefined;
        return text ? { ...x, sha256: keep(respelt(x.name, text)) } : x;
    };

    /** The version in use. Its clock was once ahead when an older one was published, so that one stands first. */
    const inUse = () => published[all.clockWasAhead ? 1 : 0];
    /** The questions of all its versions, as records may have answers to them. */
    const all = { fields: [] as Pick<Field, 'path' | 'choices'>[], clockWasAhead: false };

    /** Why it takes no draft at all. */
    const mood = { never: '' };

    const saves: FormDraftIn[] = [];
    const uploads: string[] = [];
    const asked: string[] = [];
    const forms: { name: string; draft: FormDraftIn }[] = [];
    async function answer(route: string, body: unknown): Promise<Response> {
        const part = /\/versions\/(\w+)(?:\/(\w+))?(?:\/(.+))?$/.exec(route);
        if (part) {
            const own = [draft, ...published].find((v) => v?.id === part[1]);
            if (!own) return refusal(404, 'not_found');
            if (part[2] === 'workbook') return new Response(blob(own.workbook));
            if (part[2] === 'xform') return new Response(blob(own.xform));
            if (part[2] === 'files') {
                const one = own.files.find((x) => x.name === decodeURIComponent(part[3]!));
                return one ? new Response(blob(one.sha256)) : refusal(404, 'not_found');
            }
            return json(detail(own, own === draft ? 'draft' : 'published'));
        }
        switch (route) {
            case 'POST /api/v1/projects/p/uploads': {
                const text = await (body as Blob).text();
                if (!text) return refusal(422, 'invalid', { file: 'empty' });
                uploads.push(text);
                return json({ sha256: keep(text) });
            }
            case 'GET /api/v1/forms/f':
                return json({ id: 'f', xml_form_id: 'wells', version_id: inUse()?.id ?? '' });
            case 'GET /api/v1/forms/f/submissions/fields':
                return json({ fields: all.fields });
            case 'GET /api/v1/forms/f/versions':
                return json(published.map((v) => ({ id: v.id, version: v.version })));
            case 'GET /api/v1/projects/p/list-names':
                return json([{ id: 'l1', name: 'villages' }]);
            case 'GET /api/v1/projects/p/forms':
                return json([{ xml_form_id: 'wells' }, ...forms.map(() => ({ xml_form_id: 'wells_2' }))]);
            case 'POST /api/v1/projects/p/forms': {
                const made = JSON.parse(body as string) as (typeof forms)[0];
                const wrong = wrongIn(made.draft);
                if (wrong) return wrong;
                forms.push(made);
                return json({ id: `copy${forms.length}`, project: 'p' });
            }
            case 'GET /api/v1/forms/f/draft':
                return drafts();
            case 'PUT /api/v1/forms/f/draft': {
                const d = JSON.parse(body as string) as FormDraftIn;
                const isBase = draft || d.base ? d.base === draft?.at : !d.from || d.from === inUse()?.id;
                if (!isBase) return refusal(409, 'draft_changed');
                const wrong = wrongIn(d);
                if (wrong) return wrong;
                if (mood.never) return refusal(409, mood.never);
                d.files = d.files?.map(stored) ?? [];
                saves.push(d);
                // Without a workbook the one there stays, as long as it belongs to the same XForm.
                const workbook = d.workbook ?? (d.xform === draft?.xform ? draft!.workbook : '');
                draft = { ...put({ ...d, workbook }, 'me'), id: draft?.id ?? `v${count}` };
                return drafts();
            }
        }
        throw new Error(`Nobody answers ${route}`);
    }

    /** What happens to the next requests of a route, in order. */
    const plans: { route: string; way: (go: () => Promise<Response>) => Answer }[] = [];
    const fetch = async (url: string, init: RequestInit = {}): Promise<Response> => {
        const route = `${init.method ?? 'GET'} ${url}`;
        asked.push(route);
        const at = plans.findIndex((p) => route.startsWith(p.route));
        const go = () => answer(route, init.body);
        return at < 0 ? go() : plans.splice(at, 1)[0]!.way(go);
    };
    const PUT = 'PUT /api/v1/forms/f/draft';
    return {
        fetch,
        saves,
        uploads,
        asked,
        forms,
        all,
        set never(code: string) {
            mood.never = code;
        },
        next(way: (go: () => Promise<Response>) => Answer, route = PUT) {
            plans.push({ route, way });
        },
        /** The next save arrives, and its answer does not. */
        loseAnswer() {
            this.next(async (go) => {
                await go();
                throw new TypeError('Failed to fetch');
            });
        },
        loseRequest(route = PUT) {
            this.next(() => {
                throw new TypeError('Failed to fetch');
            }, route);
        },
        refuse(status: number, code: string, fields = {}) {
            this.next(() => refusal(status, code, fields));
        },
        /** Nothing more happens to requests. */
        calm() {
            plans.length = 0;
        },
        /** What the server has. */
        get files(): FormFileIn[] {
            return (draft ?? inUse()!).files;
        },
        get book(): Workbook {
            return JSON.parse(blob((draft ?? inUse()!).workbook)!) as Workbook;
        },
        get draft() {
            return draft;
        },
        /** Why the draft cannot be published. */
        async blocks(): Promise<string[]> {
            return ((await (await drafts()).json()) as { blocks: string[] }).blocks;
        },
        keep,
        /** These came at some time, whatever is in them. */
        hold(files: readonly FormFileIn[]) {
            for (const { sha256 } of files) if (sha256) held.set(sha256, Date.now());
        },
        text: (sha: string | undefined) => blob(sha),
        otherSaves(
            next: Workbook | null,
            files: FormFileIn[] = [],
            xform = 'their form',
            unfinished = false,
            by = 'other',
        ) {
            const workbook = next ? keep(JSON.stringify(next)) : '';
            draft = put({ workbook, xform: keep(xform), files, unfinished }, by);
        },
        publish(by = 'other') {
            published.unshift({ ...draft!, by, at: Date.now() });
            draft = null;
        },
        discard() {
            draft = null;
        },
    };
}
