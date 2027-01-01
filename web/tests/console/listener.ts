// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import type { Someone } from './site';

// The other side of a webhook, and the settings that let other programs in.

export interface Said {
    body: string;
    headers: Record<string, string | string[] | undefined>;
}

/** Another program, on this computer. It answers with `status` and `text`. */
export class Listener {
    readonly said: Said[] = [];
    status = 200;
    text = 'thank you';
    private constructor(private readonly server: ReturnType<typeof createServer>) {}

    static async start(): Promise<Listener> {
        const server = createServer((q, r) => {
            let body = '';
            q.on('data', (x: Buffer) => (body += x.toString()));
            q.on('end', () => {
                me.said.push({ body, headers: q.headers });
                r.writeHead(me.status).end(me.text);
            });
        });
        const me: Listener = new Listener(server);
        await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
        return me;
    }
    get url(): string {
        return `http://localhost:${(this.server.address() as AddressInfo).port}/records`;
    }
    stop = () => new Promise((done) => this.server.close(done));
}

/** What an administrator has opened, for tests that begin after that. */
export async function allow(owner: Someone, some: { survey_apps?: boolean; hook_hosts?: string[] }) {
    const now = await owner.call('GET /api/v1/settings', {});
    await owner.put('PUT /api/v1/settings', { body: { ...now, outside: { ...now.outside, ...some } } });
}
