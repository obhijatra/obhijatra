// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { around, connected, rightsChanged, slow } from '@/console/requests';
import { ApiError } from '@/lib/api/client';
import { returns } from '@/lib/api/connection';

const { askPassword, session } = vi.hoisted(() => ({
    askPassword: vi.fn<(why: string) => Promise<boolean>>(),
    session: { me: { value: null as object | null }, refresh: vi.fn(), leave: vi.fn() },
}));
vi.mock('@/console/password', () => ({ askPassword }));
vi.mock('@/console/session', () => session);

const byHand = { background: false, heavy: false };
const refused = (status: number, code: string) => new ApiError(status, code);

/** A request that is refused once for each error and then succeeds. */
function asks(...errors: ApiError[]) {
    return vi.fn(async () => {
        const e = errors.shift();
        if (e) throw e;
        return new Response('done');
    });
}

beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    askPassword.mockResolvedValue(true);
    session.me.value = {};
});
afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
});

test('a request is repeated after the person has entered the password', async () => {
    const go = asks(refused(403, 'confirm_password'));
    expect(await (await around(go, byHand)).text()).toBe('done');
    expect(go).toHaveBeenCalledTimes(2);
    expect(askPassword).toHaveBeenCalledWith('confirm');
});

test('it is not repeated when they decline', async () => {
    askPassword.mockResolvedValue(false);
    const go = asks(refused(403, 'confirm_password'));
    await expect(around(go, byHand)).rejects.toMatchObject({ code: 'confirm_password' });
    expect(go).toHaveBeenCalledTimes(1);
});

test('requests nobody caused never ask for anything', async () => {
    const go = asks(refused(401, 'sign_in'));
    await expect(around(go, { background: true, heavy: false })).rejects.toMatchObject({ code: 'sign_in' });
    expect(askPassword).not.toHaveBeenCalled();
});

test('an ended session is only taken up again for somebody who was signed in', async () => {
    await around(asks(refused(401, 'sign_in')), byHand);
    expect(askPassword).toHaveBeenCalledWith('session');
    askPassword.mockClear();
    session.me.value = null;
    await expect(around(asks(refused(401, 'sign_in')), byHand)).rejects.toMatchObject({ code: 'sign_in' });
    expect(askPassword).not.toHaveBeenCalled();
});

test("when somebody's rights have changed, what they may do is asked again, but not the request", async () => {
    const [go, before] = [asks(refused(409, 'rights_changed')), rightsChanged.value];
    session.refresh.mockRejectedValueOnce(refused(0, 'no_connection'));
    await expect(around(go, byHand)).rejects.toMatchObject({ code: 'rights_changed' });
    expect(go).toHaveBeenCalledTimes(1);
    expect(session.refresh).toHaveBeenCalledTimes(1);
    expect(rightsChanged.value).toBe(before + 1);
});

test('the page is left when somebody else has signed in, also by a request that nobody caused', async () => {
    for (const background of [false, true]) {
        const go = asks(refused(409, 'other_person'));
        await expect(around(go, { background, heavy: false })).rejects.toMatchObject({
            code: 'other_person',
        });
        expect(go).toHaveBeenCalledTimes(1);
    }
    expect(session.leave).toHaveBeenCalledTimes(2);
});

test('a lost connection is noticed, and so is its return, but not the page of a Wi-Fi network', async () => {
    const answers = [new Response('<html>Welcome to the hotel</html>'), new Response('ok\n')];
    vi.stubGlobal(
        'fetch',
        vi.fn(async () => answers.shift()!),
    );
    const before = returns.value;
    await expect(around(asks(refused(0, 'no_connection')), byHand)).rejects.toMatchObject({ status: 0 });
    expect(connected.value).toBe(false);
    await vi.advanceTimersByTimeAsync(4_000);
    expect(connected.value).toBe(false);
    await vi.advanceTimersByTimeAsync(4_000);
    expect(connected.value).toBe(true);
    expect(returns.value).toBe(before + 1);
});

test('a slow answer is mentioned while somebody waits for it', async () => {
    let arrive: (r: Response) => void = () => {};
    const waiting = around(() => new Promise<Response>((r) => (arrive = r)), byHand);
    await vi.advanceTimersByTimeAsync(7_900);
    expect(slow.value).toBe(false);
    await vi.advanceTimersByTimeAsync(200);
    expect(slow.value).toBe(true);
    arrive(new Response());
    await waiting;
    expect(slow.value).toBe(false);
});
