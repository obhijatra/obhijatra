// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import type { Field, FormDraftIn, FormFileIn, FormVersionDetail } from '@/lib/api/types.gen';

// A server for the tests of saving. It keeps one form, takes a draft only from somebody who has seen the last one,
// and loses answers when it is told to.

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
export const refusal = (status: number, code: string, fields = {}) => json({ code, fields }, status);

export function pretend(
    book: Workbook,
    { drafted = true, unfinished = false, schema = null as FormVersionDetail['schema'] } = {},
) {
    const blobs: string[] = [];
    const keep = (text: string) => {
        if (!blobs.includes(text)) blobs.push(text);
        return `sha-${blobs.indexOf(text)}`;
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

    /** The version in use. Its clock was once ahead when an older one was published, so that one stands first. */
    const inUse = () => published[all.clockWasAhead ? 1 : 0];
    /** The questions of all its versions, as records may have answers to them. */
    const all = { fields: [] as Pick<Field, 'path' | 'choices'>[], clockWasAhead: false };

    const saves: FormDraftIn[] = [];
    const uploads: string[] = [];
    const asked: string[] = [];
    const forms: { name: string; draft: FormDraftIn }[] = [];
    async function answer(route: string, body: unknown): Promise<Response> {
        const part = /\/versions\/(\w+)(?:\/(\w+))?(?:\/(.+))?$/.exec(route);
        if (part) {
            const own = [draft, ...published].find((v) => v?.id === part[1])!;
            if (part[2] === 'workbook') return new Response(blob(own.workbook));
            if (part[2] === 'xform') return new Response(blob(own.xform));
            if (part[2] === 'files')
                return new Response(blob(own.files.find((x) => x.name === part[3])?.sha256));
            return json(detail(own, own === draft ? 'draft' : 'published'));
        }
        switch (route) {
            case 'POST /api/v1/projects/p/uploads': {
                const text = await (body as Blob).text();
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
            case 'POST /api/v1/projects/p/forms':
                forms.push(JSON.parse(body as string));
                return json({ id: `copy${forms.length}`, project: 'p' });
            case 'GET /api/v1/forms/f/draft':
                return drafts();
            case 'PUT /api/v1/forms/f/draft': {
                const d = JSON.parse(body as string) as FormDraftIn;
                if ((d.base ?? 0) !== (draft?.at ?? 0)) return refusal(409, 'draft_changed');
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
        text: (sha: string | undefined) => blob(sha),
        otherSaves(next: Workbook | null, files: FormFileIn[] = [], xform = 'their form') {
            draft = put(
                { workbook: next ? keep(JSON.stringify(next)) : '', xform: keep(xform), files },
                'other',
            );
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
