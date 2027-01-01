// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type AddressInfo, createServer, type Server as TcpServer, type Socket } from 'node:net';
import type { MailIn } from '../../src/lib/api/types.gen';
import { expect, type Someone } from './site';

/** One message, as the person who gets it reads it. */
export interface Letter {
    from: string;
    to: string;
    subject: string;
    text: string;
}

const OK: Record<string, string> = {
    '': '220 mail.example.org ready',
    EHLO: '250-mail.example.org\r\n250 8BITMIME',
    DATA: '354 go on',
    END: '250 taken',
    QUIT: '221 bye',
};

/** The letters of a text in which the bytes beside ASCII are written as =E0. */
const letters = (coded: string): string =>
    Buffer.from(
        coded.replace(/=([0-9A-F]{2})/g, (_, hex: string) => String.fromCharCode(parseInt(hex, 16))),
        'latin1',
    ).toString('utf8');

/**
 * A small made-up mail server on this computer, without encryption, as a mail program beside the server would
 * be. It keeps what it takes and sends nothing on.
 */
export class Postbox {
    /** Every letter that has arrived, the oldest first. */
    readonly all: Letter[] = [];
    /** What it answers instead of yes, by the command: MAIL, RCPT, DATA, or END for after a letter. */
    readonly says: Record<string, string> = {};
    private read = 0;
    private readonly lines = new Set<Socket>();

    private constructor(private readonly door: TcpServer) {}

    static async open(): Promise<Postbox> {
        const box: Postbox = new Postbox(createServer((line) => box.talk(line)));
        await new Promise<void>((done) => box.door.listen(0, '127.0.0.1', done));
        return box;
    }

    get port(): number {
        return (this.door.address() as AddressInfo).port;
    }

    close(): void {
        this.door.close();
        for (const line of this.lines) line.destroy();
    }

    /** Waits for the next letter that nobody has asked for yet. */
    async next(): Promise<Letter> {
        await expect.poll(() => this.all.length, 'a letter arrives').toBeGreaterThan(this.read);
        return this.all[this.read++]!;
    }

    private talk(line: Socket): void {
        this.lines.add(line);
        line.on('close', () => this.lines.delete(line)).on('error', () => undefined);
        const say = (command: string) => {
            const answer = this.says[command] ?? OK[command] ?? '250 ok';
            line.write(`${answer}\r\n`);
            return answer < '4';
        };
        let heard = '';
        let to = '';
        let inside = false;
        line.setEncoding('latin1').on('data', (more: string) => {
            heard += more;
            for (;;) {
                const end = inside ? '\r\n.\r\n' : '\r\n';
                const at = heard.indexOf(end);
                if (at < 0) return;
                const text = heard.slice(0, at);
                heard = heard.slice(at + end.length);
                if (inside) {
                    inside = false;
                    if (say('END')) this.keep(text, to);
                    continue;
                }
                const command = text.split(/[ :]/)[0]!.toUpperCase();
                if (command === 'RCPT') to = /<(.*?)>/.exec(text)?.[1] ?? '';
                inside = say(command) && command === 'DATA';
                if (command === 'QUIT') line.end();
            }
        });
        say('');
    }

    private keep(raw: string, to: string): void {
        const [head = '', ...body] = raw.replace(/^\.\./gm, '.').split('\r\n\r\n');
        const plain = head.replace(/\?=\s+=\?/g, '?==?').replace(/\r\n(?=[ \t])/g, '');
        const header = (name: string) => new RegExp(`^${name}: (.*)$`, 'mi').exec(plain)?.[1]?.trim() ?? '';
        const coded = body.join('\r\n\r\n').replace(/=\r\n/g, '');
        this.all.push({
            from: header('From'),
            to,
            subject: header('Subject')
                .replace(/=\?utf-8\?q\?(.*?)\?=/gi, (_, q: string) => q.replaceAll('_', ' '))
                .replace(/(?:=[0-9A-F]{2}[^=]*)+/g, letters),
            text: letters(coded).replaceAll('\r\n', '\n'),
        });
    }
}

/** What an owner enters for this mail server. */
export const through = (box: Postbox): Omit<MailIn, 'revision'> => ({
    host: '127.0.0.1',
    port: box.port,
    encryption: 'none',
    user: '',
    password: '',
    from: 'survey@example.org',
    name: '',
});

/** Lets the server of this owner send through the mail server, and tells it its own address for the links. */
export async function sendThrough(owner: Someone, box: Postbox): Promise<void> {
    const settings = await owner.call('GET /api/v1/settings');
    await owner.put('PUT /api/v1/settings', { body: { ...settings, url: owner.site.url } });
    await owner.put('PUT /api/v1/settings/mail', { body: through(box) });
}

/** The link in a letter, as an address of this website. */
export function linkIn(letter: Letter): string {
    const link = /^(https?:\/\/\S+?)(\/welcome#\S+)$/m.exec(letter.text);
    expect(link, letter.text).not.toBeNull();
    return link![2]!;
}
