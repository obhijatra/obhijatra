// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test, vi } from 'vitest';
import { ref } from 'vue';
import { differences, merged, useWhole } from '@/console/meanwhile';
import { ApiError } from '@/lib/api/client';

interface Role {
    name: string;
    can: Record<string, boolean>;
}
interface Stored extends Role {
    status: string;
    revision: string;
}

const start: Stored = { name: 'Helper', can: { read: true, export: true }, status: 'active', revision: '1' };
const parts = [
    { label: 'Name', of: (x: Role) => x.name },
    { label: 'Rights', of: (x: Role) => Object.keys(x.can) },
];

/** A form, and the server behind it with what somebody else has saved meanwhile. */
function page(server: Stored) {
    const draft = ref<Role>({ name: '', can: {} });
    const send = vi.fn(async (values: Role, seen: Stored) => {
        if (seen.revision !== server.revision) throw new ApiError(409, 'changed_meanwhile');
        return (server = { ...seen, ...values, revision: `${server.revision}+` });
    });
    const whole = useWhole<Role, Stored>({
        parts: () => parts,
        values: ({ name, can }) => ({ name, can }),
        read: () => draft.value,
        write: (x) => (draft.value = x),
        fetch: async () => server,
        send,
    });
    whole.take(start);
    return { draft, whole, send, now: () => server };
}

test('both changes stay when two people change different things', () => {
    const [seen, mine] = [start, { ...start, name: 'Partner' }];
    const now = { ...start, can: { read: true } };
    expect(merged(seen, mine, now)).toEqual({ ...start, name: 'Partner', can: { read: true } });
    expect(merged<object>({ a: 1, b: 1 }, { a: 1, c: 2 }, { a: 1, b: 1, d: 3 })).toEqual({
        a: 1,
        c: 2,
        d: 3,
    });
    expect(merged(['x'], ['x', 'y'], ['z'])).toEqual(['x', 'y']);
});

test('what somebody else changed is told part by part', () => {
    const now = { name: '', can: { read: true, write: true } };
    expect(differences(parts, start, start, now)).toEqual([
        { label: 'Name', now: '' },
        { label: 'Rights', added: ['write'], removed: ['export'] },
    ]);
    const turned = { ...start, can: { export: true, read: true } };
    expect(differences(parts, start, start, turned)).toEqual([]);
});

test('what two people changed in the same way is no news', () => {
    const mine = { name: 'Partner', can: { read: true, write: true } };
    const now = { name: 'Partner', can: { write: true } };
    expect(differences(parts, start, mine, now)).toEqual([{ label: 'Rights', added: [], removed: ['read'] }]);
    expect(differences(parts, start, now, now)).toEqual([]);
});

test('a refused form keeps what was typed, shows the rest as it is now, and saves the second time', async () => {
    const { draft, whole, send, now } = page({ ...start, can: { read: true }, revision: '2' });
    draft.value.name = 'Partner';
    expect(whole.dirty).toBe(true);
    await expect(whole.save()).rejects.toMatchObject({ code: 'changed_meanwhile' });
    expect(whole.changes).toEqual([{ label: 'Rights', added: [], removed: ['export'] }]);
    expect(draft.value).toEqual({ name: 'Partner', can: { read: true } });
    expect(send).toHaveBeenCalledTimes(1);

    await whole.save();
    expect(now()).toMatchObject({ name: 'Partner', can: { read: true } });
    expect([whole.dirty, whole.changes]).toEqual([false, []]);
});

test('a refused form can show the present state instead', async () => {
    const { draft, whole } = page({ ...start, name: 'Assistant', revision: '2' });
    draft.value.name = 'Partner';
    await expect(whole.save()).rejects.toThrow();
    expect(draft.value.name).toBe('Partner');
    whole.take(whole.seen!);
    expect([draft.value.name, whole.dirty, whole.changes]).toEqual(['Assistant', false, []]);
});

test('what is typed while the form is being saved stays, and is not saved yet', async () => {
    const { draft, whole, send, now } = page(start);
    draft.value.name = 'Partner';
    const real = send.getMockImplementation()!;
    const typed = Promise.resolve().then(() => {
        draft.value.name = 'Partners';
        draft.value.can = { export: true };
    });
    send.mockImplementationOnce(async (values, seen) => {
        await typed;
        return { ...(await real(values, seen)), can: { read: true, export: true, list: true } };
    });
    const saving = whole.save();
    await saving;
    expect(now()).toMatchObject({ name: 'Partner' });
    expect(draft.value).toEqual({ name: 'Partners', can: { export: true, list: true } });
    expect(whole.dirty).toBe(true);
    await whole.save();
    expect(now()).toMatchObject({ name: 'Partners' });
    expect(whole.dirty).toBe(false);
});

test('a change that the form does not show stays, without a question', async () => {
    const { draft, whole, now } = page({ ...start, status: 'disabled', revision: '2' });
    draft.value.name = 'Partner';
    await whole.save();
    expect(now()).toMatchObject({ name: 'Partner', status: 'disabled' });
});

test('a server that refuses its own present state is not asked for ever', async () => {
    const { whole, send } = page(start);
    send.mockRejectedValue(new ApiError(409, 'changed_meanwhile'));
    await expect(whole.save()).rejects.toThrow();
    expect(send).toHaveBeenCalledTimes(1);
});

test('news from the server does not overwrite what is being typed', () => {
    const { draft, whole } = page(start);
    whole.offer({ ...start, name: 'Assistant', revision: '2' });
    expect(draft.value.name).toBe('Assistant');
    draft.value.name = 'Partner';
    whole.offer(start);
    expect(draft.value.name).toBe('Partner');
});

test('the own try whose answer got lost is not the change of somebody else', async () => {
    const { draft, whole, send, now } = page({ ...start });
    const arrive = send.getMockImplementation()!;
    send.mockImplementationOnce(async (values, seen) => {
        // The server cuts off what stands around a name.
        await arrive({ ...values, name: values.name.trim() }, seen);
        throw new ApiError(0, 'no_connection');
    });
    draft.value.name = ' Partnr ';
    await expect(whole.save()).rejects.toMatchObject({ code: 'no_connection' });
    draft.value.name = 'Partner';
    await whole.save();
    expect(whole.changes).toEqual([]);
    expect(now().name).toBe('Partner');

    // Somebody else is still named.
    send.mockImplementationOnce(async (values, seen) => {
        await arrive({ ...values, name: 'Bookkeeper' }, seen);
        throw new ApiError(0, 'no_connection');
    });
    draft.value.name = 'Partners';
    await expect(whole.save()).rejects.toMatchObject({ code: 'no_connection' });
    await expect(whole.save()).rejects.toMatchObject({ code: 'changed_meanwhile' });
    expect(whole.changes).toEqual([{ label: 'Name', now: 'Bookkeeper' }]);
});
