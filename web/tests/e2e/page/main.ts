// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { Device } from '@/device';
import { type FormNode, type SessionFile, createSession, loadForm } from '@/engine';
import { Work, type Writer, picture } from '../work';

/** Fills in a form with the form engine, as the screens do. */
const write: Writer = async ({ xform, attachment, answers, old }) => {
    const form = await loadForm({ xform, attachments: attachment });
    const session = await createSession(form, {
        mode: old ? 'edit' : 'new',
        layout: 'single',
        ...(old && { record: old }),
    });
    try {
        for (const [name, answer] of Object.entries(answers)) {
            const node = session.find(`/data/${name}`) as FormNode | null;
            if (node?.kind !== 'question') throw new Error(`there is no question ${name}`);
            const set = node.setValue as (value: unknown) => void;
            if (typeof answer !== 'string') {
                set.call(node, new File([picture(answer.picture)], 'photo.jpg', { type: 'image/jpeg' }));
            } else if (node.type === 'select_one') {
                // A person can only choose what is offered.
                const choice = node.choices.find((c) => c.label.plain === answer);
                if (!choice) throw new Error(`${answer} is not among the choices`);
                set.call(node, choice.value);
            } else set.call(node, node.type === 'integer' ? Number(answer) : answer);
        }
        const end = await session.finalise();
        if (!end.ok) throw new Error(`not finished: ${end.problems.map((p) => p.question.path).join()}`);
        const { xml, instanceId, instanceName, files, missingFiles, errors } = end.record;
        if (missingFiles.length + errors.length > 0) throw new Error('something is missing or wrong');
        const all = files.map(async (f: SessionFile) => ({
            name: f.name,
            type: f.type,
            blob: await f.blob(),
        }));
        return {
            xml,
            instance: instanceId,
            title: instanceName ?? form.title,
            files: await Promise.all(all),
        };
    } finally {
        session.close();
    }
};

const device = new Device({ version: '0.1.0', language: () => 'bn' });

declare global {
    interface Window {
        work: Work;
    }
}

window.work = new Work(() => device, write);
