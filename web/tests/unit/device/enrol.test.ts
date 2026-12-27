// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, describe, expect, it, vi } from 'vitest';
import { ownAddress, readCode, readLink, readTyped, showCode } from '@/device/sync/link';
import { Field, answer, at, loseAnswer, noNetwork, times } from './field';
import { TestKey, respond } from './server';
import { goodPin } from './shared/place';

const fingerprint = 'A'.repeat(43);

describe('codes and links', () => {
    it.each([
        ['7KQ2MX4T9B', '7KQ2MX4T9B'],
        ['7kq2m-x4t9b', '7KQ2MX4T9B'],
        [' 7KQ2M X4T9B ', '7KQ2MX4T9B'],
        ['7KQ2M–X4T9B', '7KQ2MX4T9B'],
        ['oil00-11111', '0110011111'],
        ['7KQ2MX4T9', null],
        ['7KQ2MX4T9BB', null],
        ['7KQ2MX4T9U', null],
        ['7KQ2MX4T9!', null],
    ])('%s', (typed, code) => {
        expect(readCode(typed)).toBe(code);
    });

    it('shows a code in two halves', () => expect(showCode('7KQ2MX4T9B')).toBe('7KQ2M-X4T9B'));

    it('reads the link of a QR code', () => {
        expect(readLink(`https://survey.example.org/collect/#e=7KQ2MX4T9B.${fingerprint}\n`)).toEqual({
            url: 'https://survey.example.org',
            code: '7KQ2MX4T9B',
            fingerprint,
        });
        expect(readLink(`http://localhost:8080/collect/#e=7KQ2MX4T9B.${fingerprint}`).url).toBe(
            'http://localhost:8080',
        );
    });

    it.each([
        'nonsense',
        'https://survey.example.org/collect/',
        'https://survey.example.org/collect/#e=7KQ2MX4T9B',
        `https://survey.example.org/collect/#e=7KQ2MX4T9.${fingerprint}`,
        `https://survey.example.org/collect/#e=7KQ2MX4T9B.${fingerprint}A`,
        `http://survey.example.org/collect/#e=7KQ2MX4T9B.${fingerprint}`,
        // Without HTTPS only "localhost" passes, as on the server (contracts/osp-v1.md).
        `http://127.0.0.1:8080/collect/#e=7KQ2MX4T9B.${fingerprint}`,
        `http://localhost.example.org/collect/#e=7KQ2MX4T9B.${fingerprint}`,
        `javascript:alert(1)#e=7KQ2MX4T9B.${fingerprint}`,
    ])('refuses %s', (link) => {
        expect(() => readLink(link)).toThrow('bad_link');
    });

    it('reads an address and a code typed by hand', () => {
        const wanted = { url: 'https://survey.example.org', code: '7KQ2MX4T9B', fingerprint: '' };
        expect(readTyped('survey.example.org', '7kq2m-x4t9b')).toEqual(wanted);
        expect(readTyped(' https://survey.example.org/collect/ ', '7kq2m-x4t9b')).toEqual(wanted);
        expect(readTyped('localhost:8080', '7kq2m-x4t9b').url).toBe('https://localhost:8080');
        expect(() => readTyped('http://survey.example.org', '7kq2m-x4t9b')).toThrow('bad_link');
        expect(() => readTyped('http://127.0.0.1:8080', '7kq2m-x4t9b')).toThrow('bad_link');
        expect(() => readTyped('not an address', '7kq2m-x4t9b')).toThrow('bad_link');
        expect(() => readTyped('survey.example.org', '123')).toThrow('bad_code');
    });

    it.each([
        ['https://survey.example.org/collect/', 'survey.example.org'],
        ['http://localhost:8080/collect/', 'http://localhost:8080'],
        ['http://127.0.0.1:8080/collect/', 'http://localhost:8080'],
        ['http://[::1]/collect/', 'http://localhost'],
        ['http://192.168.1.20:8080/collect/', 'http://192.168.1.20:8080'],
    ])('suggests an address that it accepts itself, where there is one: %s', (page, address) => {
        expect(ownAddress(new URL(page))).toBe(address);
    });
});

describe('joining a server', () => {
    afterEach(() => vi.unstubAllGlobals());

    it('does not wait for the person to let the browser keep the data', async () => {
        const persist = vi.fn(() => new Promise<boolean>(() => {}));
        vi.stubGlobal('navigator', { userAgent: 'Firefox', storage: { persist } });
        const f = await Field.ready();
        expect(persist).toHaveBeenCalledOnce();
        expect(f.vault.unlocked).toBe(true);
    });

    it('works with a link, and the person can begin', async () => {
        const f = await Field.empty();
        f.server.addForm('form-1');
        const code = f.server.newCode('account-1', 'Rahima Test');
        const enrolment = await f.do(() => f.device.enrol(readLink(f.server.link(code))));
        expect(enrolment).toMatchObject({ person: 'Rahima Test', siteName: 'Test Organisation' });

        const engine = await f.do(() => f.device.createVault(enrolment.id, goodPin));
        expect(engine.vault.unlocked).toBe(true);
        await f.do(() => engine.sendNow());
        expect((await f.do(() => engine.vault.library.forms())).map((x) => x.item.name)).toEqual([
            'Household visit',
        ]);
        expect(await f.do(() => f.device.people())).toEqual([
            {
                id: engine.vault.person,
                name: 'Rahima Test',
                siteName: 'Test Organisation',
                pinLocked: false,
                waitMs: 0,
                leftover: false,
                refused: '',
                newer: '',
            },
        ]);
        expect(await f.do(() => f.device.unfinished())).toEqual([]);
        const [device] = f.server.devices.values();
        expect(device?.account).toBe('account-1');
    });

    it('does not let a typed code go before the person has compared the fingerprint', async () => {
        const f = await Field.empty();
        const typed = readTyped('survey.example.org', f.server.newCode());
        await expect(f.do(() => f.device.enrol(typed))).rejects.toMatchObject({ code: 'not_compared' });
        expect(f.server.log).toEqual([]);
        const found = await f.do(() => f.device.findSite(typed));
        expect(found).toEqual({
            name: 'Test Organisation',
            url: 'https://survey.example.org',
            fingerprint: f.server.key.kid.slice(0, 12),
            link: { ...typed, fingerprint: f.server.key.kid },
        });
        expect(f.server.log).toEqual(['GET /osp/v1/site']);
        expect(await f.do(() => f.device.unfinished())).toEqual([]);
        const { id } = await f.do(() => f.device.enrol(found.link));
        await f.do(() => f.device.createVault(id, goodPin));
        expect(f.server.devices.size).toBe(1);
    });

    it('stops before the code is given away when the server is not the one in the link', async () => {
        const f = await Field.empty();
        const link = readLink(f.server.link(f.server.newCode()));
        f.server.key = TestKey.make();
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'wrong_site' });
        expect(f.server.log).toEqual(['GET /osp/v1/site']);
    });

    it('believes only a description signed by the key in the link', async () => {
        const f = await Field.empty();
        const link = readLink(f.server.link(f.server.newCode()));
        const stranger = TestKey.make();
        const claims = { v: 1, id: f.server.id, name: 'x', url: 'x', seal: [f.server.recipient], iat: 1 };
        const faults: [string, unknown][] = [
            ['wrong_site', stranger.sign('site', { ...claims, jwk: stranger.jwk })],
            ['not_supported', stranger.sign('site', { ...claims, jwk: f.server.key.jwk })],
            ['not_supported', f.server.key.sign('page', { ...claims, jwk: f.server.key.jwk })],
            ['not_supported', f.server.key.sign('site', { ...claims, jwk: f.server.key.jwk, seal: [] })],
            ['not_supported', undefined],
        ];
        for (const [code, site] of faults) {
            f.between(at('GET', '/site', () => async () => answer(200, { site })));
            await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code });
            f.direct();
        }
        expect(f.server.log).toEqual([]);
        expect(await f.do(() => f.device.unfinished())).toEqual([]);
    });

    it('sends the code only sealed, and notices when somebody puts other keys in place of its own', async () => {
        const f = await Field.empty();
        const code = f.server.newCode();
        const link = readLink(f.server.link(code));
        const seen: string[] = [];
        // Someone who can open TLS, joins with the code of another person, and hands on that answer.
        const other = await Field.empty();
        f.between((next) => async (tab, url, init) => {
            seen.push(Buffer.from((init.body as Uint8Array | null) ?? []).toString());
            const real = await next(tab, url, init);
            if (init.method !== 'POST') return real;
            const { enrolled } = (await real.json()) as { enrolled: string };
            const claims = JSON.parse(
                Buffer.from(enrolled.split('.')[1] ?? '', 'base64url').toString(),
            ) as object;
            const changed = { ...claims, request_kid: other.server.key.kid };
            return answer(200, { enrolled: f.server.key.sign('enrolled', changed) });
        });
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'wrong_site' });
        expect(seen.join()).not.toContain(code);
        expect(await f.do(() => f.device.unfinished())).toEqual([]);
        f.direct();
        f.between(
            at(
                'POST',
                '/enrol',
                () => async () => answer(200, { enrolled: TestKey.make().sign('enrolled', {}) }),
            ),
        );
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'wrong_site' });
        // The code was used with these keys, so asking again gives the same device.
        f.direct();
        await f.do(() => f.device.enrol(link));
        expect(f.server.devices.size).toBe(1);
    });

    it('makes new keys when the server knows the old ones, and seals again when it cannot open', async () => {
        const f = await Field.empty();
        const link = readLink(f.server.link(f.server.newCode()));
        for (const [status, code] of [
            [409, 'key_in_use'],
            [400, 'cannot_open'],
        ] as const) {
            const tokens: string[] = [];
            const refuse = times(2, () => async () => answer(status, { code }));
            f.between(
                at('POST', '/enrol', (next) => {
                    const refusing = refuse(next);
                    return (tab, url, init) => {
                        const token = new Headers(init.headers).get('Obhijatra-Request') ?? '';
                        const [head = ''] = token.split('.');
                        tokens.push(Buffer.from(head, 'base64url').toString());
                        return refusing(tab, url, init);
                    };
                }),
            );
            // Once more is enough; after that the person hears about it.
            await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code });
            expect(new Set(tokens).size).toBe(code === 'key_in_use' ? 2 : 1);
            f.direct();
        }
        expect(f.server.log.filter((l) => l === 'GET /osp/v1/site').length).toBe(4);
        await f.do(() => f.device.enrol(link));
        expect(f.server.devices.size).toBe(1);
    });

    it('says when a code is wrong or used, or when there were too many', async () => {
        const f = await Field.empty();
        const wrong = readLink(f.server.link('0000000000'));
        await expect(f.do(() => f.device.enrol(wrong))).rejects.toMatchObject({ code: 'code_invalid' });

        const code = f.server.newCode();
        await f.do(() => f.device.enrol(readLink(f.server.link(code))));
        const other = await Field.empty();
        other.world.network = f.world.network;
        await expect(other.do(() => other.device.enrol(readLink(f.server.link(code))))).rejects.toMatchObject(
            {
                code: 'code_invalid',
            },
        );

        const tooMany = answer(429, { code: 'too_many_attempts' }, { 'Retry-After': '90' });
        f.between(at('POST', '/enrol', () => async () => tooMany));
        await expect(f.do(() => f.device.enrol(wrong))).rejects.toMatchObject({
            code: 'too_many_attempts',
            facts: { waitMs: 90_000 },
        });
    });

    it('can be tried again with the same code when the answer was lost', async () => {
        const f = await Field.empty();
        const link = readLink(f.server.link(f.server.newCode()));
        f.between(at('POST', '/enrol', times(1, loseAnswer)));
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'no_connection' });
        const { id } = await f.do(() => f.device.enrol(link));
        expect((await f.do(() => f.device.enrol(readLink(f.server.link(f.server.newCode()))))).id).not.toBe(
            id,
        );
        expect(f.server.devices.size).toBe(2);
    });

    it('goes on after the app was closed at any step, with one device on the server', async () => {
        for (let step = 1; ; step++) {
            const f = await Field.empty();
            f.server.addForm('form-1');
            const link = readLink(f.server.link(f.server.newCode()));
            let left = step;
            f.tab.killer = () => --left === 0;
            let done = false;
            void f.tab.run(async () => {
                const { id } = await f.device.enrol(link);
                await f.device.createVault(id, goodPin);
                done = true;
            });
            await f.world.quiet();
            const alive = !f.tab.dead;
            f.tab.kill();

            f.tab = f.world.tab();
            f.device = f.open(f.tab);
            await f.do(() => f.device.start());
            let [person] = await f.do(() => f.device.people());
            if (!person) {
                const [begun] = await f.do(() => f.device.unfinished());
                const { id } = begun ?? (await f.do(() => f.device.enrol(link)));
                await f.do(() => f.device.createVault(id, goodPin));
                [person] = await f.do(() => f.device.people());
            }
            expect(person).toBeDefined();
            f.engine = await f.do(() => f.device.engine(person?.id as string));
            await f.do(() => f.vault.unlock(goodPin));
            await f.sync();
            expect((await f.do(() => f.vault.library.forms())).length).toBe(1);
            expect(f.server.devices.size).toBe(1);
            f.tab.kill();
            if (alive) {
                expect(done).toBe(true);
                expect(step).toBeGreaterThan(8);
                return;
            }
        }
    }, 60_000);

    it('refuses a PIN that is too simple, and can be given up', async () => {
        const f = await Field.empty();
        const { id } = await f.do(() => f.device.enrol(readLink(f.server.link(f.server.newCode()))));
        await expect(f.do(() => f.device.createVault(id, '1234'))).rejects.toMatchObject({
            code: 'pin_too_short',
        });
        await expect(f.do(() => f.device.createVault(id, '123456'))).rejects.toMatchObject({
            code: 'pin_too_simple',
        });
        await f.do(() => f.device.cancelEnrolment(id));
        await expect(f.do(() => f.device.createVault(id, goodPin))).rejects.toMatchObject({
            code: 'not_found',
        });
    });

    it('says when there is no connection, or a login page answers', async () => {
        const f = await Field.empty();
        const link = readLink(f.server.link(f.server.newCode()));
        f.world.network = noNetwork;
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'no_connection' });
        f.world.network = async () => respond({ status: 200, body: '<html>Please sign in</html>' });
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'not_supported' });
        f.world.network = (_tab, _url, init) => f.world.silence(init);
        const start = f.world.now;
        await expect(f.do(() => f.device.enrol(link))).rejects.toMatchObject({ code: 'no_connection' });
        expect(f.world.now - start).toBe(8000);
    });
});
