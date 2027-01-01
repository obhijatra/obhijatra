// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// One record on its way from the first answer to the outbox, as the page for filling in takes it.
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { Filling, type Task } from '@/collect/state/filling';
import { t } from '@/collect/words';
import { DeviceError } from '@/device';
import type { Draft, Finished } from '@/engine/types';
import type { OpenedForm } from '@/fill';
import { Field, noNetwork } from '../device/field';

beforeAll(() => t.load());

const photo = { name: 'child.jpg', type: 'image/jpeg', size: 5, blob: async () => new Blob(['child']) };

/** A form with the photo of a child, which is asked only after "yes". */
class Page {
    readonly instance = `uuid:${crypto.randomUUID()}`;
    child = true;

    private constructor(
        readonly f: Field,
        readonly filling: Filling,
    ) {}

    static async open(f: Field, task: Task = { form: 'form-1' }): Promise<Page> {
        const page = new Page(f, await f.do(() => Filling.open(f.engine, task)));
        const session = { save: () => page.draft, outline: [], language: '' };
        const form = { languages: [] };
        page.filling.opened({ session, form } as unknown as OpenedForm);
        return page;
    }

    private xml(more: string): string {
        const { instance, child } = this;
        return `<data><children>${child ? 'yes' : 'no'}</children>${more}<meta><instanceID>${instance}</instanceID><instanceName>Rina</instanceName></meta></data>`;
    }

    /** What the form engine gives to keep: also the answer that is not asked for at the moment. */
    get draft(): Draft {
        return { xml: this.xml('<photo>child.jpg</photo>'), at: null, language: '', files: [photo] };
    }

    get finished(): Finished {
        const files = this.child ? [photo] : [];
        const xml = this.xml(this.child ? '<photo>child.jpg</photo>' : '');
        return { xml, files, instanceId: this.instance, instanceName: 'Rina' } as unknown as Finished;
    }

    /** As the page does when somebody has answered something. */
    async save(): Promise<void> {
        const { onEvent } = this.filling.plan.options;
        onEvent?.({ type: 'change' } as never);
        await this.f.do(() => this.filling.save(this.draft));
    }

    finalise = () => this.f.do(() => this.filling.finalise(this.finished));

    async stored() {
        const { record } = this.filling.plan;
        const { xml, summary } = await this.f.do(() => this.f.vault.records.open(record));
        const files = (await this.f.do(() => this.f.vault.files.list(record))).map((x) => x.name);
        return { xml, state: summary.state, files };
    }
}

describe('finishing', () => {
    it('leaves the photo of a question that is not asked now in the draft until the record is sealed', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const page = await Page.open(f);
        await page.save();
        page.child = false;
        await page.save();
        const { draft } = page;
        f.tab.full = (store) => store === 'sealed';
        await expect(page.finalise()).rejects.toMatchObject({ code: 'storage_full' });
        expect(await page.stored()).toEqual({ xml: draft.xml, state: 'draft', files: ['child.jpg'] });
        // She sees that "yes" was right.
        f.tab.full = () => false;
        page.child = true;
        await page.save();
        page.child = false;
        await page.finalise();
        expect(await page.stored()).toEqual({ xml: page.finished.xml, state: 'waiting', files: [] });
    });

    it('works for a form in which nothing was answered', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const page = await Page.open(f);
        await f.do(() => page.filling.save(page.draft));
        expect(await f.states()).toEqual([]);
        await page.finalise();
        expect(await page.stored()).toMatchObject({ xml: page.finished.xml, files: ['child.jpg'] });
        expect(await f.states()).toEqual(['waiting']);
    });

    it('is done once the record is in the outbox, also when what comes after it fails', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const page = await Page.open(f);
        await page.save();
        let packed = false;
        f.vault.subscribe((topics) => {
            packed ||= topics.includes('outbox');
        });
        f.tab.full = (store) => packed && store === 'meta';
        await page.finalise();
        expect(packed).toBe(true);
        expect(await f.states()).toEqual(['waiting']);
        f.tab.full = () => false;
        // The next one begins without the answers of this one.
        expect((await Page.open(f)).filling.plan.source.lastSaved).toBe(null);
    });
});

describe('saving', () => {
    it('does not fail because the language of the form could not be kept', async () => {
        const f = await Field.ready();
        const page = await Page.open(f);
        await page.save();
        f.tab.full = (store) => store === 'meta';
        const inBangla = { ...page.draft, language: 'বাংলা (bn)' };
        await f.do(() => page.filling.save(inBangla));
        f.tab.full = () => false;
        await f.do(() => page.filling.save(inBangla));
        expect((await Page.open(f)).filling.plan.options.language).toBe('বাংলা (bn)');
    });

    it('deletes a photo together with the answer that named it', async () => {
        const f = await Field.ready();
        const page = await Page.open(f);
        await page.save();
        const without = { ...page.draft, xml: page.draft.xml.replace('child.jpg', ''), files: [] };
        f.tab.full = (store) => store === 'bodies';
        await expect(f.do(() => page.filling.save(without))).rejects.toMatchObject({ code: 'storage_full' });
        expect(await page.stored()).toMatchObject({ xml: page.draft.xml, files: ['child.jpg'] });
        f.tab.full = () => false;
        await f.do(() => page.filling.save(without));
        expect(await page.stored()).toMatchObject({ xml: without.xml, files: [] });
    });
});

describe('a draft that is opened again', () => {
    const other = { ...photo, name: 'house.jpg' };

    /** A draft with the photo of a child, in which this photo has been changed for one of the house. */
    async function changed() {
        const f = await Field.ready();
        const first = await Page.open(f);
        await first.save();
        first.filling.letGo();
        const page = await Page.open(f, { draft: first.filling.plan.record });
        const xml = first.draft.xml.replace('child.jpg', 'house.jpg').replace('Rina', 'Karim');
        const change = () => f.do(() => page.filling.save({ ...page.draft, xml, files: [other] }));
        await change();
        return { f, first, page, xml, change };
    }
    const closed = async (f: Field, page: Page) => {
        page.filling.letGo();
        await f.world.quiet();
        return page.stored();
    };

    it('can become again what it was, with the photo that was taken out', async () => {
        const { f, first, page, xml, change } = await changed();
        expect((await page.stored()).xml).toBe(xml);
        await change();
        await f.do(() => page.filling.revert());
        expect(await closed(f, page)).toEqual({
            xml: first.draft.xml,
            state: 'draft',
            files: ['child.jpg'],
        });
        const again = await Page.open(f, { draft: page.filling.plan.record });
        const file = again.filling.plan.options.draft!.files![0]!;
        expect(await f.do(async () => (await file.blob()).text())).toBe('child');
    });

    it('loses the photo that was taken out once it is closed with the changes', async () => {
        const { f, page, xml } = await changed();
        expect(await closed(f, page)).toEqual({ xml, state: 'draft', files: ['house.jpg'] });
    });

    it('keeps the photo whose removal could not be stored, for the answers that are left name it', async () => {
        const f = await Field.ready();
        const first = await Page.open(f);
        await first.save();
        first.filling.letGo();
        const page = await Page.open(f, { draft: first.filling.plan.record });
        const without = { ...page.draft, xml: first.draft.xml.replace('child.jpg', ''), files: [] };
        f.tab.full = (store) => store === 'bodies';
        await expect(f.do(() => page.filling.save(without))).rejects.toMatchObject({ code: 'storage_full' });
        // The app is locked now, and nothing can be stored any more.
        f.tab.full = () => false;
        const left = { xml: first.draft.xml, state: 'draft', files: ['child.jpg'] };
        expect(await closed(f, page)).toEqual(left);
        // Opened once more, the photo can be removed for good.
        const next = await Page.open(f, { draft: first.filling.plan.record });
        await f.do(() => next.filling.save(without));
        expect(await closed(f, next)).toEqual({ xml: without.xml, state: 'draft', files: [] });
    });

    it('keeps the photo that is brought back when the draft is closed while that is stored', async () => {
        const f = await Field.ready();
        const first = await Page.open(f);
        await first.save();
        first.filling.letGo();
        const page = await Page.open(f, { draft: first.filling.plan.record });
        const without = { ...page.draft, xml: first.draft.xml.replace('child.jpg', ''), files: [] };
        await f.do(() => page.filling.save(without));
        const { records } = f.vault;
        const save = records.save.bind(records);
        vi.spyOn(records, 'save').mockImplementationOnce((...answers) => {
            const saved = save(...answers);
            page.filling.letGo();
            return saved;
        });
        await f.do(() => page.filling.save(first.draft));
        expect(await closed(f, page)).toEqual({ xml: first.draft.xml, state: 'draft', files: ['child.jpg'] });
    });

    it('loses it also when the browser was closed in the middle, and does not take it for its own', async () => {
        const { f, page, xml } = await changed();
        const { record } = page.filling.plan;
        await f.reopen({ unlock: true });
        expect((await page.stored()).files).toEqual(['child.jpg', 'house.jpg']);
        const next = await Page.open(f, { draft: record });
        expect(next.filling.plan.before!.files).toHaveLength(1);
        await f.do(() => next.filling.save({ ...next.draft, xml, files: [other] }));
        expect((await page.stored()).files).toEqual(['house.jpg']);
    });
});

describe('the first answers, when the browser loses its storage while they are being stored,', () => {
    /** The first write that makes a record is stored or not, and the app does not hear which. */
    function loseAnswer(f: Field, stored: boolean): void {
        const { db } = f.vault;
        const write = db.write.bind(db);
        const spy = vi.spyOn(db, 'write');
        spy.mockImplementation(async (stores, ...more) => {
            if (!stores.includes('versions' as never)) return write(stores, ...more);
            spy.mockRestore();
            if (stored) await write(stores, ...more);
            throw new DeviceError('storage_unavailable');
        });
    }
    const drafts = (f: Field) => f.do(() => f.vault.records.list('draft'));

    it.each([true, false])(
        'are one draft after the next save, had they been stored or not (%s)',
        async (was) => {
            const f = await Field.ready();
            const page = await Page.open(f);
            loseAnswer(f, was);
            await expect(page.save()).rejects.toMatchObject({ code: 'storage_unavailable' });
            expect(await drafts(f)).toHaveLength(was ? 1 : 0);
            await page.save();
            expect((await drafts(f)).map((r) => r.id)).toEqual([page.filling.plan.record]);
            await page.finalise();
            await f.sync();
            expect(await f.states()).toEqual(['sent']);
            expect(f.server.stored).toHaveLength(1);
        },
    );

    it('belong to the tab in which they were typed, and can be discarded there', async () => {
        const f = await Field.ready();
        const page = await Page.open(f);
        loseAnswer(f, true);
        await expect(page.save()).rejects.toMatchObject({ code: 'storage_unavailable' });
        const [draft] = (await drafts(f)).map((r) => r.id);
        await expect(Page.open(f, { draft: draft ?? '' })).rejects.toMatchObject({ code: 'open_elsewhere' });
        await f.do(() => page.filling.discard());
        expect(await drafts(f)).toEqual([]);
    });

    it.each([true, false])('are one correction with each photo once (%s)', async (was) => {
        const settings = { auto_send: true, keep_sent_days: 30, allow_edit_sent: true };
        const f = await Field.ready((s) => void s.addForm('form-1', { settings }));
        const { id } = await f.record({ files: { 'child.jpg': 'child', 'house.jpg': 'house' } });
        await f.sync();
        const page = await Page.open(f, { corrects: id });
        loseAnswer(f, was);
        await expect(page.save()).rejects.toMatchObject({ code: 'storage_unavailable' });
        const house = { ...photo, name: 'house.jpg' };
        await f.do(() => page.filling.save({ ...page.draft, files: [photo, house] }));
        expect(await drafts(f)).toHaveLength(1);
        expect(await page.stored()).toMatchObject({ state: 'draft', files: ['child.jpg', 'house.jpg'] });
    });
});

describe('a form that is open and not answered yet', () => {
    const versions = (f: Field) =>
        f.do(() => f.vault.db.read(['versions'], (tx) => tx.objectStore('versions').getAllKeys()));

    it('can be saved and finished although a newer version has come meanwhile', async () => {
        const f = await Field.ready();
        const [page, other] = [await Page.open(f), await Page.open(f)];
        f.server.addForm('form-1', { version_id: 'form-1-v2', version: '2' }, '<h:html>the second</h:html>');
        for (let i = 0; i < 2; i++) await f.sync();
        expect((await Page.open(f)).filling.plan.version).toBe('form-1-v2');
        await page.save();
        await page.finalise();
        await f.sync();
        expect([...f.server.records.values()].map((r) => r.xml)).toEqual([page.finished.xml]);

        // Once nobody has the old one open and its record has gone, it goes too.
        await f.do(() => f.vault.records.drop([page.filling.plan.record]));
        await f.sync();
        expect(await versions(f)).toEqual(['form-1-v1', 'form-1-v2']);
        other.filling.letGo();
        await f.sync();
        expect(await versions(f)).toEqual(['form-1-v2']);
    });

    it('says that the person has to send it, also when the office has taken the form away', async () => {
        const settings = { auto_send: false, keep_sent_days: 30, allow_edit_sent: false };
        const f = await Field.ready((s) => void s.addForm('form-1', { settings }));
        const { id } = await f.draft();
        const byHand = async () => (await Page.open(f, { draft: id })).filling.plan.byHand;
        expect(await byHand()).toBe(true);
        f.server.delete('form', 'form-1');
        await f.sync();
        expect(await f.do(() => f.vault.library.forms())).toEqual([]);
        await f.reopen({ unlock: true });
        expect(await byHand()).toBe(true);
    });

    it('says that a draft is end-to-end encrypted, also when the office has taken the form away', async () => {
        const f = await Field.ready(
            (s) => void s.addForm('form-1', { encryption: { mode: 'e2ee', recipients: [s.recipient] } }),
        );
        await f.accept('form-1');
        const { id } = await f.draft();
        const sealed = async () => (await Page.open(f, { draft: id })).filling.plan.sealed;
        expect(await sealed()).toBe(true);
        f.server.delete('form', 'form-1');
        await f.sync();
        await f.reopen({ unlock: true });
        expect(await sealed()).toBe(true);
    });

    it('keeps the record that it corrects, although the time of that record is over', async () => {
        const settings = { auto_send: true, keep_sent_days: 1, allow_edit_sent: true };
        const f = await Field.ready((s) => void s.addForm('form-1', { settings }));
        const { id } = await f.record();
        await f.sync();
        const page = await Page.open(f, { corrects: id });
        f.world.now += 25 * 3_600_000;
        await f.do(() => f.vault.records.purge());
        await page.save();
        expect(await f.states()).toEqual(['draft', 'sent']);
        page.filling.letGo();
        await f.do(() => f.vault.records.purge());
        expect(await f.states()).toEqual(['draft']);
    });
});
