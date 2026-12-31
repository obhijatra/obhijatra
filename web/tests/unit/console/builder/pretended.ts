// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import type { FormDraftIn, FormFileIn, FormVersionDetail } from '@/lib/api/types.gen';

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

export function pretend(book: Workbook, { drafted = true, unfinished = false } = {}) {
    const blobs: string[] = [];
    const keep = (text: string) => {
        if (!blobs.includes(text)) blobs.push(text);
        return `sha-${blobs.indexOf(text)}`;
    };
    const blob = (sha: string | undefined) => (sha ? blobs[Number(sha.slice(4))] : undefined);
    const people: Record<string, string> = { me: 'Rahima', other: 'Karim' };
    let count = 0;
    let last = 0;
    const put = (d: Partial<FormDraftIn> & { workbook: string }, by: string): Version => ({
        id: `v${++count}`,
        version: `202612270${count}`,
        by,
        at: (last = Math.max(Date.now(), last + 1)),
        xform: d.xform ?? keep('first form'),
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
        schema: null,
    });
    const drafts = () =>
        draft
            ? json({
                  draft: detail(draft, 'draft'),
                  saved_by: { id: draft.by, name: people[draft.by] },
                  unfinished: draft.unfinished,
              })
            : refusal(404, 'no_draft');

    const saves: FormDraftIn[] = [];
    const uploads: string[] = [];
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
                return json({ id: 'f', version_id: published[0]?.id ?? '' });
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
        const at = plans.findIndex((p) => route.startsWith(p.route));
        const go = () => answer(route, init.body);
        return at < 0 ? go() : plans.splice(at, 1)[0]!.way(go);
    };
    const PUT = 'PUT /api/v1/forms/f/draft';
    return {
        fetch,
        saves,
        uploads,
        forms,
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
        /** What the server has. */
        get book(): Workbook {
            return JSON.parse(blob((draft ?? published[0]!).workbook)!) as Workbook;
        },
        get draft() {
            return draft;
        },
        text: (sha: string | undefined) => blob(sha),
        otherSaves(next: Workbook | null, files: FormFileIn[] = [], xform = 'their form') {
            draft = put(
                { workbook: next ? keep(JSON.stringify(next)) : '', xform: keep(xform), files },
                'other',
            );
        },
        publish(by = 'other') {
            published.unshift({ ...draft!, id: `v${++count}`, by, at: Date.now() });
            draft = null;
        },
        discard() {
            draft = null;
        },
    };
}
