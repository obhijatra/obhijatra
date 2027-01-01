// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { form, input, META } from '../../unit/engine/form';

/** What one block of ten questions asks. The later ones depend on the first ones, as in real forms. */
const KINDS = [
    'name',
    'age',
    'works',
    'crops',
    'income',
    'day',
    'reason',
    'steps',
    'village',
    'left',
] as const;

const items = (...values: string[]) =>
    values.map((v) => `<item><label>${v}</label><value>${v}</value></item>`).join('');

/**
 * A long form: blocks of ten questions, every fifth block on one screen. Each block adds up its own numbers, and
 * a total over all of them is worked out again after every answer.
 */
export function bigForm(questions = 500): string {
    const blocks = Array.from({ length: questions / KINDS.length }, (_, i) => `b${i + 1}`);
    const each = (part: (block: string) => string) => blocks.map(part).join('');
    return form({
        data: `${each((b) => `<${b}>${KINDS.map((k) => `<${k}/>`).join('')}<sum/></${b}>`)}<total/>${META}`,
        binds: `${each((b) => {
            const bind = (kind: string, rest: string) => `<bind nodeset="/data/${b}/${kind}" ${rest}/>`;
            return [
                bind('name', 'type="string" required="true()"'),
                bind('age', 'type="int" constraint=". &lt; 120 and . &gt;= 0"'),
                bind('works', 'type="string"'),
                bind('crops', 'type="string"'),
                bind('income', `type="decimal" relevant="/data/${b}/works = 'yes'"`),
                bind('day', 'type="date" constraint=". &lt;= today()"'),
                bind('reason', `type="string" relevant="/data/${b}/works = 'no'"`),
                bind('steps', 'type="int"'),
                bind('village', `type="string" relevant="selected(/data/${b}/crops, 'rice')"`),
                bind('left', 'type="string"'),
                bind(
                    'sum',
                    `type="decimal" calculate="coalesce(/data/${b}/age, 0) + coalesce(/data/${b}/income, 0)"`,
                ),
            ].join('');
        })}<bind nodeset="/data/total" type="decimal" calculate="${blocks.map((b) => `/data/${b}/sum`).join(' + ')}"/>`,
        body: blocks
            .map((b, i) => {
                const label = (kind: string) =>
                    `<label>${kind} in ${b} of <output value="/data/${b}/name"/>, <output value="/data/total"/></label>`;
                const one = (kind: string, ...values: string[]) =>
                    `<select1 ref="/data/${b}/${kind}">${label(kind)}${items(...values)}</select1>`;
                return `<group ref="/data/${b}"${i % 5 === 4 ? ' appearance="field-list"' : ''}><label>Block ${b}</label>${[
                    input(`${b}/name`),
                    input(`${b}/age`),
                    one('works', 'yes', 'no', 'sometimes'),
                    `<select ref="/data/${b}/crops">${label('crops')}${items('rice', 'jute', 'lentils', 'chilli')}</select>`,
                    input(`${b}/income`),
                    input(`${b}/day`),
                    input(`${b}/reason`),
                    `<range ref="/data/${b}/steps" start="0" end="10" step="1">${label('steps')}</range>`,
                    one('village', 'north', 'south', 'east', 'west'),
                    input(`${b}/left`),
                ].join('')}</group>`;
            })
            .join(''),
    });
}
