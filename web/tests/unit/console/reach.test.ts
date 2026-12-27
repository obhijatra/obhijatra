// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { reach } from '@/console/areas/messages/reach';
import type { Me, Person, RoleOut } from '@/lib/api/types.gen';

const roles = [{ id: 'supervisor', can: ['message.send'] }] as RoleOut[];
const limit = { kind: 'match', field: 'district', property: 'district' };
const person = (id: string, district: string, of: object[] = []) =>
    ({ id, name: id, properties: { district }, roles: of }) as unknown as Person;

test('Whoever writes to a district reaches its people, whichever way the name was typed', () => {
    const team = [
        person('mina', 'নেত্রকোনা স\u09df', [{ role: 'supervisor', rows: limit }]),
        person('karim', 'নেত্রকোনা স\u09af\u09bc'),
        person('sima', 'সিলেট'),
        person('nobody', ''),
    ];
    const { limited, people } = reach({ id: 'mina', can: [] } as unknown as Me, team, roles);
    expect(limited).toBe(true);
    expect(people.map((x) => x.id)).toEqual(['mina', 'karim']);
});

test('Capitals count, as they do for the server, which decides', () => {
    const team = [person('mina', 'Dhaka', [{ role: 'supervisor', rows: limit }]), person('karim', 'dhaka')];
    const { people } = reach({ id: 'mina', can: [] } as unknown as Me, team, roles);
    expect(people.map((x) => x.id)).toEqual(['mina']);
});
