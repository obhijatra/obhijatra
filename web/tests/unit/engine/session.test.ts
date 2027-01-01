// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What the screens build on beyond the rules of forms, which conformance.test.ts covers. Runs in a browser. */

import { readFileSync } from 'node:fs';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import type { QuestionOf, SessionEvent } from '@/engine/types';
import { openBrowser, type EngineBrowser } from './browser';
import { form, input, META, photo } from './form';

let browser: EngineBrowser;
beforeAll(async () => {
    browser = await openBrowser();
}, 120_000);
afterAll(() => browser?.close());

/** Runs in the browser, so it can use nothing from this file but its argument. */
function inBrowser<T, A = string>(run: (given: A) => Promise<T>, given: A): Promise<T> {
    return browser.page.evaluate(run as never, given as never) as Promise<T>;
}

const simple = form({
    data: `<name/><age/><photo/>${META}`,
    binds: '<bind nodeset="/data/age" type="int" relevant="/data/name != \'\'" constraint=". &lt; 120"/>',
    body: input('name', 'Name') + input('age', 'Age of &lt;output value="/data/name"/&gt;') + photo('photo'),
});

const entries = form({
    data: `<hh jr:template=""><name/><photo/><cow jr:template=""><tag/></cow></hh><hh><name/><photo/></hh>${META}`,
    body: `<group ref="/data/hh"><label>Household</label><repeat nodeset="/data/hh">
        ${input('hh/name')}${photo('hh/photo')}
        <group ref="/data/hh/cow"><label>Cow</label><repeat nodeset="/data/hh/cow">${input('hh/cow/tag')}</repeat></group>
    </repeat></group>`,
});

describe('paths', () => {
    it('lead to the question, not to a group without a name around it', async () => {
        const xform = form({
            data: `<a/><b/>${META}`,
            body: `<group><label>Only words</label>${input('a')}${input('b')}</group>`,
        });
        const found = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            return ['/data/a', 'a', '/data/b'].map((path) => {
                const node = session.find(path);
                return node && `${node.kind} ${node.label?.plain}`;
            });
        }, xform);
        expect(found).toEqual(['question a', 'question a', 'question b']);
    });
});

describe('reactivity', () => {
    it('tells Vue about what changes, and only about that', async () => {
        const seen = await inBrowser(async (xform) => {
            const { engine, vue } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const name = session.find('name')!;
            const age = session.find('age')!;
            const log: string[] = [];
            vue.watchEffect(() => log.push(`name ${String('value' in name && name.value)}`), {
                flush: 'sync',
            });
            vue.watchEffect(() => log.push(`age applies ${age.relevant}`), { flush: 'sync' });
            const pages = vue.computed(() => session.pages.map((p) => p.node?.field));
            const before = pages.value;
            if (name.kind === 'question' && name.type === 'text') name.setValue('Asha');
            return { log, before, after: pages.value };
        }, simple);
        expect(seen).toEqual({
            log: ['name null', 'age applies false', 'name Asha', 'age applies true'],
            before: ['name', 'photo'],
            after: ['name', 'age', 'photo'],
        });
    });

    it('tells once what follows from many first answers', async () => {
        const first = 'event="odk-instance-first-load odk-new-repeat" value="1 + 1"';
        const xform = form({
            data: `<n/><v jr:template=""><h/></v><total/>${META}`,
            binds: '<bind nodeset="/data/n" type="int"/><bind nodeset="/data/total" type="int" calculate="sum(/data/v/h)"/>',
            body: `${input('n')}${input('total')}<group ref="/data/v"><label>Visit</label>
                <repeat nodeset="/data/v" jr:count="/data/n">${input('v/h')}<setvalue ref="/data/v/h" ${first}/></repeat></group>`,
        });
        const seen = await inBrowser(async (xform) => {
            const { engine, vue } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const [n, total] = ['n', 'total'].map((field) => session.find(field) as QuestionOf<'integer'>);
            const log: unknown[] = [];
            vue.watchEffect(() => log.push(total?.value), { flush: 'sync' });
            n?.setValue(50);
            return log;
        }, xform);
        expect(seen).toEqual([0, 100]);
    });

    it('gives the same objects as long as nothing changes', async () => {
        const same = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const name = session.find('name')!;
            return [
                name.label === name.label,
                session.pages === session.pages,
                session.page === session.pages[0],
            ];
        }, simple);
        expect(same).toEqual([true, true, true]);
    });
});

describe('files', () => {
    it('go with the draft and the record under names made here', async () => {
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            let session = await engine.createSession(definition, { mode: 'new' });
            const photo = () => {
                const node = session.find('photo');
                if (node?.kind !== 'question' || node.type !== 'image') throw new Error('no photo');
                return node;
            };
            photo().setValue(new File(['first'], 'My house, Asha.JPG', { type: 'image/jpeg' }));
            photo().setValue(new File(['second'], '../../etc/x.JPG', { type: 'image/jpeg' }));
            const draft = session.save();
            session.close();
            session = await engine.createSession(definition, { mode: 'new', draft });
            const text = await (await photo().value?.blob())?.text();
            const result = await session.finalise();
            if (!result.ok) throw new Error('not finalised');
            const { files, missingFiles, xml } = result.record;
            return {
                draft: draft.files.length,
                text,
                names: files.map((f) => f.name),
                type: files[0]?.type,
                size: files[0]?.size,
                missingFiles,
                inRecord: xml.includes(`<photo>${files[0]?.name}</photo>`),
            };
        }, simple);
        expect(got).toMatchObject({
            draft: 1,
            text: 'second',
            type: 'image/jpeg',
            size: 6,
            missingFiles: [],
        });
        expect(got.names).toEqual([expect.stringMatching(/^\d+-[a-z0-9]+\.jpg$/)]);
        expect(got.inRecord).toBe(true);
    });

    it('stay in the draft while their question does not apply, and out of the record', async () => {
        const xform = form({
            data: `<name/><photo/>${META}`,
            binds: '<bind nodeset="/data/photo" type="binary" relevant="/data/name = \'\'"/>',
            body: input('name') + photo('photo'),
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const [photo, name] = [session.find('photo'), session.find('name')];
            if (photo?.kind !== 'question' || photo.type !== 'image') throw new Error('no photo');
            if (name?.kind !== 'question' || name.type !== 'text') throw new Error('no name');
            photo.setValue(new Blob(['x'], { type: 'image/png' }));
            name.setValue('Asha');
            const result = await session.finalise();
            return { draft: session.save().files.length, sent: result.ok && result.record.files.length };
        }, xform);
        expect(got).toEqual({ draft: 1, sent: 0 });
    });

    it('are named when the record has them and the device does not', async () => {
        const missing = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const record = {
                xml: '<data id="test"><name>A</name><photo>roof.jpg</photo><meta><instanceID>uuid:1</instanceID></meta></data>',
            };
            const session = await engine.createSession(await engine.loadForm({ xform }), {
                mode: 'edit',
                record,
            });
            const result = await session.finalise();
            return result.ok && result.record.missingFiles;
        }, simple);
        expect(missing).toEqual(['roof.jpg']);
    });

    it('can be put in fields that no question asks for, and come back with a draft', async () => {
        const xform = readFileSync(
            new URL('../../../../conformance/forms/meta.xml', import.meta.url),
            'utf8',
        );
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            let session = await engine.createSession(definition, { mode: 'new' });
            session.attach('meta/audit', new Blob(['event,node\n'], { type: 'text/csv' }), 'audit.csv');
            const refused: string[] = [];
            for (const [field, name] of [
                ['farmer', 'a.txt'],
                ['nothing', 'a.txt'],
                ['meta/audit', '../a.csv'],
            ]) {
                try {
                    session.attach(field as string, new Blob(['x']), name);
                } catch (e) {
                    refused.push(e instanceof engine.FormError ? e.code : String(e));
                }
            }
            const draft = session.save();
            session = await engine.createSession(definition, { mode: 'new', draft });
            const result = await session.finalise();
            const { audit, recordAudio, usesLocation, usesLastSaved } = definition;
            return {
                refused,
                audit,
                recordAudio,
                usesLocation,
                usesLastSaved,
                files: result.ok && result.record.files.map((f) => f.name),
                inRecord: result.ok && result.record.xml.includes('<audit>audit.csv</audit>'),
            };
        }, xform);
        expect(got).toMatchObject({
            refused: ['field_unknown', 'field_unknown', 'answer_invalid'],
            files: ['audit.csv'],
            inRecord: true,
            usesLocation: true,
            usesLastSaved: true,
            recordAudio: { field: 'sound', quality: 'voice-only' },
            audit: {
                field: 'meta/audit',
                locationPriority: 'balanced',
                locationMinInterval: 60,
                trackChanges: true,
            },
        });
    });
});

describe('entries of a repeat', () => {
    it('come back whole when taking one out is undone', async () => {
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const repeat = session.find('/data/hh');
            if (repeat?.kind !== 'repeat') throw new Error('no repeat');
            const answer = (path: string, text: string) => {
                const node = session.find(path);
                if (node?.kind !== 'question' || node.type !== 'text') throw new Error(`no ${path}`);
                node.setValue(text);
            };
            repeat.add();
            answer('/data/hh[1]/name', 'Asha');
            answer('/data/hh[2]/name', 'Babul');
            const photo = session.find('/data/hh[1]/photo');
            if (photo?.kind === 'question' && photo.type === 'image') photo.setValue(new Blob(['x']));
            const cows = session.find('/data/hh[1]/cow');
            if (cows?.kind !== 'repeat') throw new Error('no cows');
            while (cows.instances.length < 2) cows.add();
            answer('/data/hh[1]/cow[2]/tag', 'c2');
            const whole = session.save().xml;
            const undo = repeat.remove(repeat.instances[0]!);
            const without = session.save();
            undo();
            const files = session.save().files.length;
            return {
                same: session.save().xml === whole,
                files,
                without: [without.files.length, without.xml],
            };
        }, entries);
        expect(got).toMatchObject({ same: true, files: 1 });
        expect(got.without[0]).toBe(0);
        expect(got.without[1]).not.toContain('Asha');
    });

    it('keep what their lists do not have at the moment, also while it is hidden and the draft is saved', async () => {
        const tool = (name: string) => `<item><label>${name}</label><value>${name}</value></item>`;
        const xform = form({
            data: `<team jr:template=""><here/><own/><wanted/></team><team><here/><own/><wanted/></team>${META}`,
            model: `<instance id="tool"><root>${['net', 'spade', 'hoe'].map((t) => `<item><name>${t}</name></item>`).join('')}</root></instance>`,
            binds: `<bind nodeset="/data/team/own" type="string" relevant="../here != 'no'"/><bind nodeset="/data/team/wanted" type="string" relevant="../here != 'no'"/>`,
            body: `<group ref="/data/team"><label>Team</label><repeat nodeset="/data/team">
                ${input('team/here')}<select1 ref="/data/team/own"><label>own</label>${tool('net')}${tool('hoe')}</select1>
                <select ref="/data/team/wanted"><label>wanted</label><itemset nodeset="instance('tool')/root/item[name != current()/../own]"><value ref="name"/><label ref="name"/></itemset></select>
            </repeat></group>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const team = session.find('/data/team');
            if (team?.kind !== 'repeat') throw new Error('no repeat');
            const answer = (field: string, value: string | string[]) => {
                const node = session.find(`/data/team[1]/${field}`);
                if (node?.kind !== 'question') throw new Error(`no ${field}`);
                (node.setValue as (value: string | string[]) => void)(value);
            };
            const wanted = () => {
                const node = session.find('/data/team[1]/wanted');
                return node?.kind === 'question' && node.relevant ? node.value : 'hidden';
            };
            answer('own', 'hoe');
            answer('wanted', ['net', 'spade']);
            answer('own', 'net');
            const seen = [wanted()];
            session.save();
            answer('here', 'no');
            seen.push(wanted());
            team.remove(team.instances[0]!)();
            answer('here', 'yes');
            seen.push(wanted());
            answer('own', 'hoe');
            return [...seen, wanted()];
        }, xform);
        expect(got).toEqual([['spade'], 'hidden', ['spade'], ['net', 'spade']]);
    });

    it('can be the choices of a question within one of them, those of the same household only', async () => {
        const who = (name: string, list: string) =>
            `<select1 ref="/data/hh/person/${name}"><label>${name}</label><itemset nodeset="${list}"><value ref="name"/><label ref="name"/></itemset></select1>`;
        const lists = {
            // pyxform writes it like this. JavaRosa refuses to open such a form.
            near: "..[./name != '']",
            mixed: "randomize(..[./name != ''], 3)",
            // All but the guest whom the household names.
            hosts: '..[ ./name  !=  ./././hh/guest ]',
            others: '../../person[name != current()/../name]',
            full: '/data/hh/person',
            // All households, and the author says so.
            all: "../../../hh/person[name != '']",
        };
        const fields = Object.keys(lists).map((name) => `<${name}/>`);
        const person = `<name/>${fields.join('')}`;
        const xform = form({
            data: `<hh jr:template=""><guest/><person jr:template="">${person}</person><person>${person}</person></hh><hh><guest/><person>${person}</person></hh>${META}`,
            body: `<group ref="/data/hh"><label>Household</label><repeat nodeset="/data/hh">${input('hh/guest')}<group ref="/data/hh/person"><label>Person</label><repeat nodeset="/data/hh/person">
                ${input('hh/person/name')}${Object.entries(lists)
                    .map(([name, list]) => who(name, list))
                    .join('')}
            </repeat></group></repeat></group>`,
        });
        const got = await inBrowser(
            async ({ xform, names }) => {
                const { engine } = globalThis.tools;
                const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
                const add = (path: string) => {
                    const node = session.find(path);
                    if (node?.kind === 'repeat') node.add();
                };
                add('/data/hh');
                add('/data/hh[2]/person');
                for (const [path, name] of [
                    ['/data/hh[1]/person[1]/name', 'Asha'],
                    ['/data/hh[2]/person[1]/name', 'Bina'],
                    ['/data/hh[2]/person[2]/name', 'Chitra'],
                    ['/data/hh[1]/guest', 'Chitra'],
                    ['/data/hh[2]/guest', 'Bina'],
                ]) {
                    const node = session.find(path!);
                    if (node?.kind === 'question' && node.type === 'text') node.setValue(name!);
                }
                return names.map((name) => {
                    const node = session.find(`/data/hh[2]/person[2]/${name}`);
                    return node?.kind === 'question' && [name, ...node.choices.map((c) => c.value)];
                });
            },
            { xform, names: Object.keys(lists) },
        );
        expect(got).toEqual([
            ['near', 'Bina', 'Chitra'],
            ['mixed', 'Chitra', 'Bina'],
            ['hosts', 'Chitra'],
            ['others', 'Bina'],
            ['full', 'Bina', 'Chitra'],
            ['all', 'Asha', 'Bina', 'Chitra'],
        ]);
    });

    it('keep their ID when an earlier one goes', async () => {
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const repeat = session.find('/data/hh');
            if (repeat?.kind !== 'repeat') throw new Error('no repeat');
            const second = repeat.add();
            const { id } = second;
            repeat.remove(repeat.instances[0]!);
            return { same: repeat.instances[0]?.id === id, path: second.path, position: second.position };
        }, entries);
        expect(got).toEqual({ same: true, path: '/data/hh[1]', position: 1 });
    });
});

describe('entries that are set aside', () => {
    it('are kept with the draft: their files, their own entries, and where they were', async () => {
        const cows = `<group ref="/data/hh/cow"><label>Cow</label><repeat nodeset="/data/hh/cow" jr:count="/data/hh/cows">${input('hh/cow/tag')}</repeat></group>`;
        const xform = form({
            data: `<hh jr:template=""><cows/><cow><tag/></cow></hh><n/><p><photo/></p>${META}`,
            binds:
                '<bind nodeset="/data/n" type="int"/><bind nodeset="/data/hh/cows" type="int"/>' +
                '<bind nodeset="/data/p/photo" type="binary"/>',
            body:
                `<group ref="/data/hh"><label>Household</label><repeat nodeset="/data/hh">${input('hh/cows')}${cows}</repeat></group>` +
                `${input('n')}<group ref="/data/p"><label>Photo</label><repeat nodeset="/data/p" jr:count="/data/n">${photo('p/photo')}</repeat></group>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            let session = await engine.createSession(definition, { mode: 'new' });
            const question = (path: string) => {
                const node = session.find(path);
                if (node?.kind !== 'question') throw new Error(`no ${path}`);
                return node as unknown as { value: unknown; setValue(value: unknown): void };
            };
            const repeat = (path: string) => {
                const node = session.find(path);
                if (node?.kind !== 'repeat') throw new Error(`no ${path}`);
                return node;
            };
            const again = async () => {
                const draft = session.save();
                session.close();
                session = await engine.createSession(definition, { mode: 'new', draft });
                return draft;
            };
            repeat('/data/hh').add();
            repeat('/data/hh').add();
            question('/data/hh[2]/cows').setValue(3);
            question('/data/hh[2]/cow[3]/tag').setValue('<7> & more');
            question('/data/n').setValue(1);
            question('/data/p[1]/photo').setValue(new File(['x'], 'a.jpg', { type: 'image/jpeg' }));
            question('/data/hh[2]/cows').setValue(1);
            question('/data/n').setValue(0);
            const draft = await again();
            const names = draft.files.map((f) => f.name);
            const aside = [repeat('/data/hh[2]/cow').setAside, repeat('/data/p').setAside];
            const end = await session.finalise();
            // The first household goes; the second is the first now, with what was set aside in it.
            const undo = repeat('/data/hh').remove(repeat('/data/hh').instances[0]!);
            await again();
            question('/data/hh[1]/cows').setValue(3);
            question('/data/n').setValue(1);
            const back = [
                question('/data/hh[1]/cow[3]/tag').value,
                (question('/data/p[1]/photo').value as { name: string }).name === names[0],
            ];
            return {
                files: names.length,
                aside,
                record: end.ok && [end.record.files.length, end.record.xml.includes('more')],
                back,
                undo: typeof undo,
            };
        }, xform);
        expect(got).toEqual({
            files: 1,
            aside: [1, 1],
            record: [0, false],
            back: ['<7> & more', true],
            undo: 'function',
        });
    });

    it('count only when a person has answered something in them', async () => {
        const xform = form({
            data: `<n/><v jr:template=""><what/><day/></v><v><what>x</what><day/></v>${META}`,
            binds: '<bind nodeset="/data/n" type="int"/><setvalue ref="/data/v/day" event="odk-instance-first-load" value="today()"/>',
            body: `${input('n')}<group ref="/data/v"><label>Visit</label><repeat nodeset="/data/v" jr:count="/data/n">${input('v/what')}${input('v/day')}<setvalue ref="/data/v/day" event="odk-new-repeat" value="today()"/></repeat></group>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const give = (path: string, value: unknown) =>
                (session.find(path) as unknown as { setValue(value: unknown): void }).setValue(value);
            const counted = (n: number) => {
                give('/data/n', n);
                const repeat = session.find('/data/v');
                return repeat?.kind === 'repeat' && repeat.setAside;
            };
            const seen = [counted(0), counted(2), counted(0)];
            counted(2);
            give('/data/v[2]/what', 'planted trees');
            return [...seen, counted(0), counted(1), counted(2), counted(0)];
        }, xform);
        expect(got).toEqual([0, 0, 0, 1, 1, 0, 1]);
    });

    it('go and come back with the entry that they belong to', async () => {
        const xform = form({
            data: `<hh jr:template=""><cows/><cow><tag/></cow></hh>${META}`,
            binds: '<bind nodeset="/data/hh/cows" type="int"/>',
            body: `<group ref="/data/hh"><label>Household</label><repeat nodeset="/data/hh">${input('hh/cows')}<group ref="/data/hh/cow"><label>Cow</label><repeat nodeset="/data/hh/cow" jr:count="/data/hh/cows">${input('hh/cow/tag')}</repeat></group></repeat></group>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const households = session.find('/data/hh');
            if (households?.kind !== 'repeat') throw new Error('no repeat');
            households.add();
            const give = (path: string, value: unknown) =>
                (session.find(path) as unknown as { setValue(value: unknown): void }).setValue(value);
            give('/data/hh[1]/cows', 2);
            give('/data/hh[1]/cow[2]/tag', '7');
            give('/data/hh[1]/cows', 1);
            households.remove(households.instances[0]!)();
            give('/data/hh[1]/cows', 2);
            const tag = session.find('/data/hh[1]/cow[2]/tag');
            return tag?.kind === 'question' && tag.value;
        }, xform);
        expect(got).toBe('7');
    });
});

describe('a rule that cannot be worked out', () => {
    it('is known from the start, with the words of the form, and until it can be', async () => {
        const xform = form({
            data: `<a>(x</a><b/>${META}`,
            binds: '<bind nodeset="/data/b" type="string" calculate="regex(\'x\', /data/a)"/>',
            body: input('a'),
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const before = session.errors;
            const a = session.find('a');
            if (a?.kind !== 'question' || a.type !== 'text') throw new Error('no question');
            a.setValue('x');
            return { before, after: session.errors };
        }, xform);
        expect(got).toEqual({
            before: [{ path: '/data/b', reason: '(x: Unterminated group' }],
            after: [],
        });
    });
});

describe('triggers', () => {
    const trigger = (target: string, value: string) =>
        `<setvalue ref="/data/${target}" event="xforms-value-changed" value="${value}"/>`;
    const asked = (name: string, inside: string) =>
        `<input ref="/data/${name}"><label>${name}</label>${inside}</input>`;
    const answer = (xform: string) =>
        inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const a = session.find('a');
            if (a?.kind !== 'question' || a.type !== 'text') throw new Error('no question');
            a.setValue('1');
            const end = await session.finalise();
            return { answer: a.value, errors: end.ok && end.record.errors };
        }, xform);

    it('that set each other off without end are stopped, and named as an error of the form', async () => {
        const xform = form({
            data: `<a/><b/>${META}`,
            body: asked('a', trigger('b', '/data/a + 1')) + asked('b', trigger('a', '/data/b + 1')),
        });
        const { errors } = await answer(xform);
        expect(errors).toEqual([{ path: '/data/a', reason: expect.stringContaining('without end') }]);
    });

    it('that mean one field of several entries are an error of the form, and change nothing', async () => {
        const xform = form({
            data: `<a/><hh><x/></hh><hh><x/></hh>${META}`,
            body: `${asked('a', trigger('hh/x', '/data/a'))}<group ref="/data/hh"><repeat nodeset="/data/hh">${input('hh/x')}</repeat></group>`,
        });
        expect(await answer(xform)).toEqual({
            answer: '1',
            errors: [{ path: '/data/hh[1]/x', reason: expect.stringContaining('more than one entry') }],
        });
    });
});

describe('a choice that has left its list', () => {
    const record = (inside: string) =>
        `<data id="test">${inside}<meta><instanceID>uuid:1</instanceID></meta></data>`;

    it('stays in a draft that is opened with a newer list, until another is taken', async () => {
        const xform = form({
            data: `<who/>${META}`,
            model: '<instance id="people" src="jr://file-csv/people.csv"/>',
            body: `<select1 ref="/data/who"><label>who</label><itemset nodeset="instance('people')/root/item[status = 'open']"><value ref="name"/><label ref="label"/></itemset></select1>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const load = (csv: string) =>
                engine.loadForm({ xform, attachments: () => Promise.resolve(`name,label,status\n${csv}`) });
            const who = (session: Awaited<ReturnType<typeof engine.createSession>>) => {
                const node = session.find('who');
                if (node?.kind !== 'question' || node.type !== 'select_one') throw new Error('no question');
                return node;
            };
            let session = await engine.createSession(await load('h1,One,open\nh2,Two,open'), { mode: 'new' });
            who(session).setValue('h1');
            const draft = session.save();
            const seen = [];
            for (const list of ['h1,One,visited\nh2,Two,open', 'h2,Two,open', 'h2,Two,visited']) {
                session = await engine.createSession(await load(list), { mode: 'new', draft });
                const { value, choices } = who(session);
                seen.push([value, ...choices.map((c) => `${c.label.plain}${c.gone ? ' (gone)' : ''}`)]);
            }
            return seen;
        }, xform);
        expect(got).toEqual([
            ['h1', 'Two', 'One (gone)'],
            ['h1', 'Two', 'h1 (gone)'],
            ['h1', 'h1 (gone)'],
        ]);
    });

    it('is kept too where the choices are written within the question, by their words or by their texts', async () => {
        const item = (label: string, value: string) => `<item>${label}<value>${value}</value></item>`;
        const text = (id: string, words: string) => `<text id="${id}"><value>${words}</value></text>`;
        const xform = form({
            data: `<a/><b/>${META}`,
            model: `<itext><translation lang="English (en)">${text('/data/b:label', 'b')}${text('/data/b/x:label', 'Ex')}</translation></itext>`,
            body:
                `<select1 ref="/data/a"><label>a</label>${item('<label>Ex</label>', 'x')}</select1>` +
                `<select ref="/data/b"><label ref="jr:itext('/data/b:label')"/>${item(`<label ref="jr:itext('/data/b/x:label')"/>`, 'x')}</select>`,
        });
        const got = await inBrowser(
            async ({ xform, xml }) => {
                const { engine } = globalThis.tools;
                const session = await engine.createSession(await engine.loadForm({ xform }), {
                    mode: 'edit',
                    record: { xml },
                });
                const end = await session.finalise();
                const labels = ['a', 'b'].map((path) => {
                    const node = session.find(path);
                    return node?.kind === 'question' && node.choices.map((c) => c.label.plain);
                });
                return { labels, xml: end.ok && end.record.xml };
            },
            { xform, xml: record('<a>old</a><b>x old</b>') },
        );
        expect(got.labels).toEqual([
            ['Ex', 'old'],
            ['Ex', 'old'],
        ]);
        expect(got.xml).toContain('<a>old</a><b>x old</b>');
    });
});

describe('a session', () => {
    it('has the letters in its drafts and its record that the form has', async () => {
        const word = 'ব\u09dcবা\u09dcি\u09df';
        const xform = form({
            data: `<${word}/><which/>${META}`,
            body: `${input(word)}<select1 ref="/data/which"><label>Which</label><item><label>A</label><value>${word}</value></item></select1>`,
            version: word,
        });
        const written = await inBrowser(
            async ({ xform, word }) => {
                const { engine } = globalThis.tools;
                const definition = await engine.loadForm({ xform });
                const session = await engine.createSession(definition, { mode: 'new' });
                for (const [name, value] of [
                    [word, word.normalize('NFC')],
                    ['which', word],
                ] as const)
                    (session.find(name) as { setValue?(value: string): void }).setValue!(value);
                const draft = session.save();
                const again = await engine.createSession(definition, { mode: 'new', draft });
                const done = await again.finalise();
                return [draft.xml, done.ok ? done.record.xml : ''];
            },
            { xform, word },
        );
        for (const xml of written) {
            expect(xml).toContain(`version="${word}"`);
            expect(xml).toContain(`<${word}>${word}</${word}><which>${word}</which>`);
        }
    });

    it.each(['/data/b', '../b', './../b', 'current()/../b', '../b[1 = 1]'])(
        'fills in the field that an action names as %s',
        async (ref) => {
            const action = `<setvalue event="xforms-value-changed" ref="${ref}" value="../a + 1"/></input>`;
            const xform = form({
                data: `<a/><b/>${META}`,
                body: input('a').replace('</input>', action) + input('b'),
            });
            const xml = await inBrowser(async (xform) => {
                const { engine } = globalThis.tools;
                const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
                (session.find('a') as { setValue?(value: string): void }).setValue!('4');
                return session.save().xml;
            }, xform);
            expect(xml).toContain('<a>4</a><b>5</b>');
        },
    );

    it('can have a random ID also where the form makes one from an answer', async () => {
        const answer = '11111111-1111-4111-8111-111111111111';
        const [before, after] = form({
            data: `<name/><shown/>${META}`,
            binds: '<bind nodeset="/data/shown" type="string" calculate="/data/meta/instanceID"/>',
            body: input('name'),
        }).split('jr:preload="uid"/>');
        const asAnswered = `${before}/>${after}`.replace(
            '</input>',
            `<setvalue event="xforms-value-changed" ref="../meta/instanceID" value="concat('uuid:', /data/name)"/></input>`,
        );
        const byRule = `${before}calculate="concat('uuid:', /data/name)"/>${after}`;
        const byAction = `${before}/><setvalue event="odk-instance-first-load" ref="/data/meta/instanceID">uuid:${answer}</setvalue>${after}`;
        for (const xform of [byRule, byAction, asAnswered]) {
            const records = await inBrowser(
                async ({ xform, answer }) => {
                    const { engine } = globalThis.tools;
                    const definition = await engine.loadForm({ xform });
                    const fill = async (options: object) => {
                        const session = await engine.createSession(definition, { mode: 'new', ...options });
                        (session.find('name') as { setValue?(value: string): void }).setValue!(answer);
                        const draft = session.save();
                        const done = await session.finalise();
                        return { draft, ...(done.ok ? done.record : { instanceId: '', xml: '' }) };
                    };
                    const own = await fill({});
                    const prefill = { 'meta/instanceID': `uuid:${answer}` };
                    const first = await fill({ randomId: true, prefill });
                    const again = await fill({ randomId: true, draft: first.draft });
                    const other = await fill({ randomId: true });
                    return [own, first, again, other].map(({ instanceId, xml }) => ({ instanceId, xml }));
                },
                { xform, answer },
            );
            const [own, first, again, other] = records.map((r) => r.instanceId);
            expect(own).toBe(`uuid:${answer}`);
            expect(first).toMatch(/^uuid:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/);
            expect(again).toBe(first);
            expect(new Set([own, first, other]).size).toBe(3);
            for (const { instanceId, xml } of records) {
                expect(xml).toContain(`<shown>${instanceId}</shown>`);
                expect(xml).toContain(`instanceID>${instanceId}<`);
            }
        }
    });

    it('tells what happens, without the answers', async () => {
        const events = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const seen: SessionEvent[] = [];
            let time = 1000;
            const session = await engine.createSession(await engine.loadForm({ xform }), {
                mode: 'new',
                now: () => time++,
                onEvent: (e) => seen.push(e),
            });
            const name = session.find('name');
            if (name?.kind === 'question' && name.type === 'text') name.setValue('Asha');
            session.next();
            const age = session.find('age');
            if (age?.kind === 'question' && age.type === 'integer') age.setValue(500);
            session.next();
            if (age?.kind === 'question') age.clear();
            await session.finalise();
            return seen.map((e) => {
                const what = 'question' in e ? e.question.field : 'page' in e ? e.page?.node?.field : null;
                return [e.type, e.at, what ?? ('count' in e ? e.count : null)];
            });
        }, simple);
        expect(events).toEqual([
            ['open', 1000, null],
            ['page', 1001, 'name'],
            ['change', 1002, 'name'],
            ['page', 1003, 'age'],
            ['change', 1004, 'age'],
            ['problems', 1005, 1],
            ['change', 1006, 'age'],
            ['finalise', 1007, null],
        ]);
    });

    it('can show the whole form on one page', async () => {
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), {
                mode: 'new',
                layout: 'single',
            });
            const age = session.find('age')!;
            const { page, pages } = session;
            const here = [pages.length, page?.kind, page?.questions.map((q) => q.field), session.goTo(age)];
            const move = session.next();
            return [...here, move.moved, session.page];
        }, simple);
        expect(got).toEqual([1, 'form', ['name', 'photo'], false, true, null]);
    });

    it('has an outline, a count of answers and a share done', async () => {
        const xform = readFileSync(
            new URL('../../../../conformance/forms/household.xml', import.meta.url),
            'utf8',
        );
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const before = session.progress;
            const name = session.find('jogajog/nam');
            if (name?.kind === 'question' && name.type === 'text') name.setValue('করিমন');
            session.goTo('end');
            return {
                outline: session.outline.map((o) => [o.depth, o.node.path, o.page.node?.path]),
                summary: session.summary,
                progress: [before, session.progress],
                number: session.pages.map((p) => [p.number.section, p.number.question]),
            };
        }, xform);
        expect(got.outline).toEqual([
            [0, '/data/jogajog', '/data/jogajog/nam'],
            [1, '/data/jogajog/nam', '/data/jogajog/nam'],
            [1, '/data/jogajog/phone', '/data/jogajog/phone'],
            [1, '/data/jogajog/zila', '/data/jogajog/zila'],
            [0, '/data/sadasya_talika', '/data/sadasya_talika'],
            [1, '/data/sadasya_talika/mot', '/data/sadasya_talika'],
            [0, '/data/sadasya', '/data/sadasya'],
            [1, '/data/sadasya[1]', '/data/sadasya[1]/s_nam'],
            [2, '/data/sadasya[1]/s_nam', '/data/sadasya[1]/s_nam'],
            [2, '/data/sadasya[1]/boyosh', '/data/sadasya[1]/boyosh'],
            [0, '/data/montobbo', '/data/montobbo'],
        ]);
        expect(got.summary).toEqual({ answered: 1, notRelevant: 2, leftBlank: 2, problems: 4 });
        expect(got.progress).toEqual([0, 1]);
        expect(got.number[1]).toEqual([1, 2]);
    });

    it('does not take the head of a table of choices for a question', async () => {
        const row = (name: string, look: string) =>
            `<select1 ref="/data/t/${name}" appearance="${look}"><label>${name}</label><item><label>Yes</label><value>y</value></item></select1>`;
        const xform = form({
            data: `<t><head/><a/><b/></t>${META}`,
            body: `<group ref="/data/t" appearance="field-list"><label>Table</label>${row('head', 'label')}${row('a', 'list-nolabel')}${row('b', 'list-nolabel')}</group>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const { page, outline, summary } = session;
            return {
                shown: page?.nodes.length,
                asked: page?.questions.map((q) => q.field),
                listed: outline.map((o) => o.node.field),
                blank: summary.leftBlank,
            };
        }, xform);
        expect(got).toEqual({ shown: 3, asked: ['t/a', 't/b'], listed: ['t', 't/a', 't/b'], blank: 2 });
    });

    it('shows a finished record as it is, and lets nothing change it', async () => {
        const xform = form({
            data: `<name/><doubled/><day/>${META}`,
            binds: '<bind nodeset="/data/doubled" type="string" readonly="true()" calculate="concat(/data/name, /data/name)"/><bind nodeset="/data/day" type="date" jr:preload="date" jr:preloadParams="today"/>',
            body: input('name') + input('doubled') + input('day'),
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const record = {
                xml: '<data id="test"><name>A</name><doubled>as it was</doubled><day>2020-01-01</day><meta><instanceID>uuid:1</instanceID></meta></data>',
            };
            const session = await engine.createSession(await engine.loadForm({ xform }), {
                mode: 'view',
                record,
            });
            const [name, doubled, day] = ['name', 'doubled', 'day'].map((f) => session.find(f));
            if (name?.kind !== 'question' || name.type !== 'text') throw new Error('no name');
            let code = '';
            try {
                name.setValue('B');
            } catch (e) {
                code = e instanceof engine.FormError ? e.code : String(e);
            }
            const values = [name, doubled, day].map((n) => (n && 'value' in n ? n.value : null));
            return { code, readonly: name.readonly, values };
        }, xform);
        expect(got).toEqual({
            code: 'question_readonly',
            readonly: true,
            values: ['A', 'as it was', '2020-01-01'],
        });
    });

    it('refuses to go on once it is closed', async () => {
        const codes = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const name = session.find('name')!;
            session.close();
            session.close();
            const tries = [
                () => session.save(),
                () => name.kind === 'question' && name.type === 'text' && name.setValue('x'),
                () => session.finalise(),
            ];
            const codes: string[] = [];
            for (const attempt of tries) {
                try {
                    await attempt();
                } catch (e) {
                    codes.push(e instanceof engine.FormError ? e.code : String(e));
                }
            }
            return codes;
        }, simple);
        expect(codes).toEqual(['session_closed', 'question_readonly', 'session_closed']);
    });

    it('can be opened many times, also two at once', async () => {
        const ids = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            const ids = new Set<string>();
            const first = await engine.createSession(definition, { mode: 'new' });
            for (let i = 0; i < 12; i++) {
                const session = await engine.createSession(definition, { mode: 'new' });
                const name = session.find('name');
                if (name?.kind === 'question' && name.type === 'text') name.setValue(`n${i}`);
                const result = await session.finalise();
                if (result.ok && result.record.xml.includes(`<name>n${i}</name>`))
                    ids.add(result.record.instanceId);
                session.close();
                if (i === 6) first.close();
            }
            return ids.size;
        }, simple);
        expect(ids).toBe(12);
    });

    it('gives a correction an ID of its own, and names the record before it once', async () => {
        const xform = form({
            data: '<name/><meta><instanceID/><deprecatedID/></meta>',
            binds: '<bind nodeset="/data/meta/deprecatedID" type="string"/>',
            body: input('name'),
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            const finish = async (options: Parameters<typeof engine.createSession>[1]) => {
                const session = await engine.createSession(definition, options);
                const result = await session.finalise();
                session.close();
                return result.ok ? result.record : null;
            };
            const within = (xml = '', tag = '') =>
                [...xml.matchAll(new RegExp(`<(?:orx:)?${tag}>([^<]*)<`, 'g'))].map((m) => m[1]);
            const xml = '<data id="test"><name>A</name><meta><instanceID>uuid:1</instanceID></meta></data>';
            const first = await finish({ mode: 'edit', record: { xml } });
            const second = await finish({ mode: 'edit', record: { xml: first!.xml } });
            // An earlier version of the app could write such a draft.
            const old = xml.replace('</meta>', '<deprecatedID>uuid:1</deprecatedID></meta>');
            const third = await finish({ mode: 'edit', draft: { xml: old } });
            const records = [first, second, third];
            return {
                old: records.map((r) => within(r?.xml, 'deprecatedID')),
                own: records.map((r) => within(r?.xml, 'instanceID')),
                given: records.map((r) => r?.instanceId),
            };
        }, xform);
        expect(got.old).toEqual([['uuid:1'], [got.given[0]], ['uuid:1']]);
        expect(got.own).toEqual(got.given.map((id) => [id]));
        expect(new Set([...got.given, 'uuid:1']).size).toBe(4);
    });

    it('starts from the record that was last saved', async () => {
        const xform = readFileSync(
            new URL('../../../../conformance/forms/meta.xml', import.meta.url),
            'utf8',
        );
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            const village = async () => {
                const session = await engine.createSession(definition, { mode: 'new' });
                const node = session.find('village');
                const value = node && 'value' in node ? node.value : undefined;
                session.close();
                return value;
            };
            const open = await engine.createSession(definition, { mode: 'new' });
            const before = await village();
            definition.setLastSaved('<data id="meta"><village>North</village></data>');
            const after = await village();
            definition.setLastSaved(null);
            const last = await village();
            open.close();
            return [before, after, last];
        }, xform);
        expect(got).toEqual([null, 'North', null]);
    });

    it.each([
        ['<data id="other"/>', 'record_wrong_form'],
        ['<data id="test">', 'record_not_xml'],
        ['<!DOCTYPE data><data id="test"/>', 'form_has_doctype'],
    ])('refuses the record %s', async (xml, code) => {
        const got = await inBrowser(
            async ({ xform, xml }) => {
                const { engine } = globalThis.tools;
                const definition = await engine.loadForm({ xform });
                return engine.createSession(definition, { mode: 'edit', record: { xml } }).then(
                    () => 'opened',
                    (e: unknown) => (e instanceof engine.FormError ? e.code : String(e)),
                );
            },
            { xform: simple, xml },
        );
        expect(got).toBe(code);
    });
});

describe('words and pictures', () => {
    const translated = form({
        data: `<name/><seen/>${META}`,
        binds: '<bind nodeset="/data/seen" type="string"/>',
        model: `<itext><translation lang="English (en)"><text id="name:label">
            <value>**Name** of <output value="/data/name"/></value>
            <value form="image">jr://images/small.png</value><value form="big-image">jr://images/large.png</value>
            <value form="audio">jr://audio/name.mp3</value></text>
            <text id="group:label"><value>About &lt;b&gt;you&lt;/b&gt;</value></text></translation></itext>`,
        body: `<group><label ref="jr:itext('group:label')"/><input ref="/data/name"><label ref="jr:itext('name:label')"/><hint>Press [here](javascript:alert(1)) or [there](https://example.org/a)</hint></input></group>`,
    });

    it('are safe pieces of text, with the names of files beside them', async () => {
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const name = session.find('name');
            if (name?.kind !== 'question' || name.type !== 'text') throw new Error('no name');
            name.setValue('<img src=x onerror=alert(1)> *A*');
            return {
                label: name.label?.nodes,
                hint: name.hint?.nodes,
                media: name.media,
                group: session.outline[0]?.node.label?.plain,
                languages: (await engine.loadForm({ xform })).languages,
            };
        }, translated);
        expect(got.label).toEqual([
            { kind: 'strong', children: [{ kind: 'text', text: 'Name' }] },
            { kind: 'text', text: ' of ' },
            { kind: 'text', text: ' ' },
            { kind: 'emphasis', children: [{ kind: 'text', text: 'A' }] },
        ]);
        expect(JSON.stringify(got.hint)).not.toContain('javascript:');
        expect(JSON.stringify(got.hint)).toContain('"href":"https://example.org/a"');
        expect(got.media).toEqual({
            image: 'small.png',
            bigImage: 'large.png',
            audio: 'name.mp3',
            video: null,
        });
        expect(got.group).toBe('About <b>you</b>');
        expect(got.languages).toEqual([{ name: 'English (en)', tag: 'en', isDefault: true }]);
    });

    it('have the numbers that the form gives them', async () => {
        const xform = form({
            data: `<age/><rules/><place/>${META}`,
            model: `<itext><translation lang="en"><text id="q"><value>Place</value><value form="guidance">3. Ask
4. Write</value></text></translation></itext>`,
            body: `${input('age', '12) Age')}${input('rules', '**Rules**\n12. Ask first\n13. Then write\n- one\n- two')}
                <input ref="/data/place"><label>7) *Place* of <output value="/data/age"/></label><hint ref="jr:itext('q')"/></input>`,
        });
        const got = await inBrowser(async (xform) => {
            const { engine } = globalThis.tools;
            const session = await engine.createSession(await engine.loadForm({ xform }), { mode: 'new' });
            const [age, rules, place] = ['age', 'rules', 'place'].map((name) => {
                const node = session.find(name);
                if (node?.kind !== 'question') throw new Error(`no ${name}`);
                return node;
            });
            if (age?.type === 'text') age.setValue('3) x');
            return {
                plain: [age, rules, place].map((q) => q?.label?.plain),
                guidance: place?.guidance?.plain,
                lists: JSON.stringify(rules?.label?.nodes).match(/"kind":"(?:bullets|numbers)"/g),
            };
        }, xform);
        expect(got).toEqual({
            plain: ['12) Age', 'Rules\n12. Ask first\n13. Then write\none\ntwo', '7) Place of 3) x'],
            guidance: '3. Ask\n4. Write',
            lists: ['"kind":"bullets"'],
        });
    });

    it('have no signs of ours in them where a line begins with HTML, or in code', async () => {
        const label = (text: string) =>
            text.replaceAll('<', '&lt;').replaceAll('$', '<output value="/data/a"/>');
        const labels = {
            steps: 'Do this:\n1. Wash\n2) Dry\n3\\. as written',
            block: '<div style="text-align:center">Do this:\n1. Wash\n2) Dry\n3\\. as written</div>',
            table: '<table><tr><td>\n1. Wash</td></tr></table>',
            code: 'Press `*\n1. #`',
            paragraph: '<p style="color:red">Name: $, once more: $</p>',
            comment: '<div title="$">Name: <!-- $ --><i>$</i></div>',
            key: 'Press `*$`',
        };
        const xform = form({
            data: `<a/>${Object.keys(labels)
                .map((name) => `<${name}/>`)
                .join('')}${META}`,
            model: `<itext><translation lang="en"><text id="q"><value>Q</value><value form="guidance">${label(labels.paragraph)}</value></text></translation></itext>`,
            body:
                input('a') +
                Object.entries(labels)
                    .map(([name, text]) =>
                        input(name, label(text)).replace('</input>', `<hint ref="jr:itext('q')"/></input>`),
                    )
                    .join(''),
        });
        const read = (answer: string) =>
            inBrowser(
                async ({ xform, names, answer }) => {
                    const { engine } = globalThis.tools;
                    const session = await engine.createSession(await engine.loadForm({ xform }), {
                        mode: 'new',
                    });
                    const a = session.find('a');
                    if (a?.kind === 'question' && a.type === 'text') a.setValue(answer);
                    const nodes = names.map((name) => session.find(name));
                    return {
                        labels: Object.fromEntries(nodes.map((n, i) => [names[i], n?.label?.plain])),
                        guidance: nodes[0]?.kind === 'question' && nodes[0].guidance?.nodes,
                    };
                },
                { xform, names: Object.keys(labels), answer },
            );
        const got = await read('Asha');
        expect(got.labels).toEqual({
            steps: 'Do this:\n1. Wash\n2) Dry\n3. as written',
            block: 'Do this:\n1. Wash\n2) Dry\n3\\. as written',
            table: '\n1. Wash',
            code: 'Press *\n1. #',
            paragraph: 'Name: Asha, once more: Asha',
            comment: 'Name: Asha',
            key: 'Press *Asha',
        });
        // Whatever a person types stays text, letter by letter.
        const typed = '<img src=x onerror=alert(1)> &lt;b&gt; $& `x`';
        const other = await read(typed);
        expect(other.labels).toMatchObject({
            paragraph: `Name: ${typed}, once more: ${typed}`,
            comment: `Name: ${typed}`,
            key: `Press *${typed}`,
        });
        expect(other.guidance).toEqual([{ kind: 'text', text: `Name: ${typed}, once more: ${typed}` }]);
    });
});
