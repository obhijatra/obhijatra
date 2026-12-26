// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { address } from '../../src/lib/api/client';
import type { RecordOut } from '../../src/lib/api/types.gen';
import { Phone, publish, visit, visitForm, visits } from './phone';
import { OWNER, Someone, test as base } from './site';

// A form after some weeks of field work: reviewed records, a record that two people have changed, one
// that was put aside and one in the bin. Everything in it is made up.

export interface Fieldwork {
    form: string;
    /** Records by what they are good for in a test. */
    records: {
        /** With pictures, sound and a signature. Corrected at the office. */
        corrected: string;
        sentBack: string;
        approved: string;
        conflict: string;
        aside: string;
        binned: string;
        /** Made in a minute, far away from all others, and two with the same answers. */
        quick: string;
        far: string;
        equal: [string, string];
        /** Nothing is special about these, so that a test may change them. */
        plain: string[];
    };
}

/** The records of a form whose name or ID has these words in it. */
export async function find(
    who: Someone,
    form: string,
    search: string,
    more: { quarantined?: string; deleted?: string } = {},
): Promise<RecordOut[]> {
    const page = await who.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form },
        body: { records: { search, ...more }, limit: 200 },
    });
    return page.rows;
}

export const review = (who: Someone, form: string, ids: string[], state: string, note = '') =>
    who.call('POST /api/v1/forms/{form}/submissions/review', { path: { form }, body: { ids, state, note } });

/** Corrects a record at the office, as the website does. */
export async function correct(
    who: Someone,
    record: string,
    reason: string,
    change: (xml: string) => string,
): Promise<void> {
    const path = { submission: record };
    const old = await (
        await who.http.get(address('GET /api/v1/submissions/{submission}/xml', { path }))
    ).text();
    const detail = await who.call('GET /api/v1/submissions/{submission}', { path });
    const instance = /<instanceID>([^<]*)/.exec(old)![1]!;
    const xml = change(old)
        .replace(/<deprecatedID>[^<]*<\/deprecatedID>/, '')
        .replace(
            /<instanceID>[^<]*<\/instanceID>/,
            `<instanceID>uuid:${crypto.randomUUID()}</instanceID><deprecatedID>${instance}</deprecatedID>`,
        );
    const res = await who.http.post(address('POST /api/v1/submissions/{submission}/revisions', { path }), {
        multipart: { about: JSON.stringify({ reason, keep: detail.files.map((f) => f.name) }), xml },
    });
    if (!res.ok()) throw new Error(await res.text());
}

export async function fieldwork(
    owner: Someone,
    project: string,
    { name = 'Household visit', count = 36 }: { name?: string; count?: number } = {},
): Promise<Fieldwork> {
    const form = await publish(
        owner,
        project,
        name,
        visitForm.replace('<h:title>Household visit', `<h:title>${name}`),
    );
    const rina = await Phone.connect(owner, project, 'Rina Das');
    const mizan = await Phone.connect(owner, project, 'Mizan Rahman');
    const households = [...visits(0, 4, { files: true }), ...visits(4, count)];
    const dhaka = { spot: '23.810300 90.412500 8.0 12.0' };
    const odd = [
        visit(count + 1, { minutes: 1 }),
        visit(count + 2, { answers: dhaka }),
        visit(count + 3),
        visit(count + 3),
    ];
    const half = Math.ceil(count / 2);
    const onPhone = await rina.send(form, households.slice(0, half));
    await mizan.send(form, [...households.slice(half), ...odd]);
    const [quick, far, one, two] = await Promise.all(
        odd.map(async (o) => (await find(owner, form, o.instance))[0]!.id),
    );
    const idOf = async (n: number) => (await find(owner, form, households[n]!.instance))[0]!.id;
    const [corrected, sentBack, approved, conflict, binned, ...others] = await Promise.all(
        [0, 1, 2, 3, 4, 5, 6, 7, 8].map(idOf),
    );

    await owner.call('POST /api/v1/submissions/{submission}/comments', {
        path: { submission: corrected! },
        body: { note: 'The neighbour says there are three people in this house.' },
    });
    await correct(owner, corrected!, 'Phoned the family: a child was born in November.', (xml) =>
        xml.replace(/<size>\d+</, '<size>3<').replace(/<income>\d+</, '<income>6200<'),
    );
    await review(owner, form, [approved!, ...others.map((id) => id!)], 'approved');
    await review(
        owner,
        form,
        [sentBack!],
        'has_issues',
        'The number of people does not fit the list. Please ask again.',
    );

    // Rina corrects a record on her phone while somebody at the office does the same.
    await review(owner, form, [conflict!], 'has_issues', 'Is the income right?');
    await rina.sync();
    const again = visit(3, {
        files: true,
        corrects: households[3]!.instance,
        answers: { income: '9400', water: 'yes' },
    });
    await rina.finish(form, [again], onPhone[3]);
    await correct(owner, conflict!, 'The income was typed with one digit too many.', (xml) =>
        xml.replace(/<income>\d+</, '<income>940<'),
    );
    await rina.sync();

    // Mizan leaves the project while one record is still on his phone.
    const late = visit(count);
    await mizan.finish(form, [late]);
    const person = await owner.call('GET /api/v1/people/{person}', { path: { person: mizan.person } });
    for (const role of person.roles)
        await owner.call('DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}', {
            path: { project, person: person.id, grant: role.id },
        });
    await mizan.sync().catch(() => undefined);
    const [aside] = await find(owner, form, late.instance, { quarantined: 'with' });

    await owner.call('POST /api/v1/forms/{form}/submissions/delete', {
        path: { form },
        body: { ids: [binned!] },
    });
    const plain = await Promise.all(Array.from({ length: Math.min(10, count - 9) }, (_, i) => idOf(9 + i)));
    return {
        form,
        records: {
            quick: quick!,
            far: far!,
            equal: [one!, two!],
            plain,
            corrected: corrected!,
            sentBack: sentBack!,
            approved: approved!,
            conflict: conflict!,
            aside: aside!.id,
            binned: binned!,
        },
    };
}

/** A form of its own, for which two people sent a record with the same ID. Gives the one put aside. */
export async function twins(owner: Someone, project: string): Promise<{ form: string; aside: string }> {
    const form = await publish(
        owner,
        project,
        'Two phones',
        visitForm
            .replaceAll('household-visit', 'two-phones')
            .replace('<h:title>Household visit', '<h:title>Two phones'),
    );
    const one = visit(1);
    one.xml = one.xml.replace('household-visit', 'two-phones');
    const two = { ...one, xml: one.xml.replace(/<income>\d+</, '<income>7310<') };
    await (await Phone.connect(owner, project, 'Rina Das')).send(form, [one]);
    await (await Phone.connect(owner, project, 'Mizan Rahman')).send(form, [two]);
    const both = await find(owner, form, '', { quarantined: 'with' });
    return { form, aside: both.find((r) => r.quarantine)!.id };
}

/**
 * A form that only its key opens, with this many records, and the ID of one that has files. The first
 * `before` of them were sent before the encryption was turned on.
 */
export async function sealedForm(
    owner: Someone,
    project: string,
    count: number,
    { name = 'Health questions', before = 0 } = {},
): Promise<{ form: string; key: string; pictured: string }> {
    const key = await generateHybridIdentity();
    const recipients = [await identityToRecipient(key)];
    const form = await publish(
        owner,
        project,
        name,
        visitForm
            .replaceAll('household-visit', 'health')
            .replace('<h:title>Household visit', `<h:title>${name}`),
        before ? [] : recipients,
    );
    const phone = await Phone.connect(owner, project, 'Rina Das');
    const households = [...visits(0, 3, { files: true }), ...visits(3, count)];
    const all = households.map((h) => ({ ...h, xml: h.xml.replace('household-visit', 'health') }));
    if (before) {
        await phone.send(form, all.splice(0, before));
        const body = { mode: 'e2ee', recipients };
        await owner.call('PUT /api/v1/forms/{form}/encryption', { path: { form }, body });
        await phone.sync();
    }
    await phone.send(form, all);
    return { form, key, pictured: households[0]!.instance };
}

/** The text of a key file, as the page that makes keys writes it. */
export const keyFile = (key: string) => ({
    name: 'obhijatra-key-office.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from(`# The key of a made-up form.\n${key}\n`),
});

/** One project with field work, for all tests of a file that change nothing the others look at. */
export const test = base.extend<object, { field: Fieldwork & { project: string } }>({
    field: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const { id } = await owner.project('Household survey 2027');
            await use({ project: id, ...(await fieldwork(owner, id)) });
        },
        { scope: 'worker', timeout: 120_000 },
    ],
});
