// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Writer, picture } from './work';

/** Writes records as the form engine does. That needs the XML of a browser, which Node does not have. */
export const byHand: Writer = async ({ xform, attachment, answers, old }) => {
    const [, id = ''] = /<data id="([^"]+)"/.exec(xform) ?? [];
    const instance = `uuid:${crypto.randomUUID()}`;
    const { name = '', age = '', height = '', photo } = answers;
    const value = (tag: string) => new RegExp(`<${tag}>([^<]*)</${tag}>`).exec(old?.xml ?? '')?.[1] ?? '';
    const deprecated = old ? `<deprecatedID>${value('instanceID')}</deprecatedID>` : '';
    const meta = (inside = '') =>
        `<meta>${inside}<instanceID>${instance}</instanceID>${deprecated}</meta></data>`;
    const file = typeof photo === 'object' ? photo.picture : 0;
    const start = `<data id="${id}" version="1">`;
    const plain = { instance, title: String(name) };
    if (id === 'entity-new') {
        const label = `<label>${name} ${height} m</label>`;
        const entity = `<entity dataset="trees" create="1" id="${crypto.randomUUID()}">${label}</entity>`;
        const xml = `${start}<name>${name}</name><height>${height}</height><keep>yes</keep>${meta(entity)}`;
        return { ...plain, xml, files: [] };
    }
    if (id === 'entity-change') {
        const lines = ((await (await attachment('trees.csv'))?.text()) ?? '').split('\r\n');
        const [row, , version, trunk, branch] = (
            lines.find((l) => l.includes(`${answers.tree}`)) ?? ''
        ).split(',');
        const entity =
            `<entity dataset="trees" update="1" id="${row}" baseVersion="${version}" ` +
            `trunkVersion="${trunk}" branchId="${branch}"/>`;
        return {
            ...plain,
            xml: `${start}<tree>${row}</tree><height>${height}</height>${meta(entity)}`,
            files: [],
        };
    }
    const [kept] = old?.files ?? [];
    const now = kept
        ? { name: kept.name, type: kept.type, blob: await kept.blob() }
        : { name: 'photo.jpg', type: 'image/jpeg', blob: new Blob([picture(file)]) };
    return {
        ...plain,
        xml:
            `${start}<name>${name || value('name')}</name><age>${age}</age>` +
            `<photo>${now.name}</photo>${meta(`<instanceName>${name || value('name')}</instanceName>`)}`,
        files: [now],
    };
};
