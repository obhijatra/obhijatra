// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What the screens build on beyond the rules of forms, which conformance.test.ts covers. Runs in a browser. */

import { readFileSync } from 'node:fs';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import type { SessionEvent } from '@/engine/types';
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

describe('a session', () => {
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
});
