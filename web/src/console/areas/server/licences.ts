// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** The work of other people inside the program, and its terms. */
export interface Licence {
    name: string;
    text: string;
}

const RULE = '='.repeat(80);

/** Takes apart a file in which each name stands between two lines of "=", with its terms below. */
export function sectionsOf(file: string): Licence[] {
    const [, ...parts] = `\n${file}`.split(`\n${RULE}\n`);
    const all: Licence[] = [];
    for (let i = 0; i + 1 < parts.length; i += 2)
        all.push({ name: parts[i]!.trim(), text: parts[i + 1]!.trim() });
    return all;
}

/** The same for the file of the converter: lines of "-" between the programs, which begin with their names. */
export function programsOf(file: string): Licence[] {
    const [, ...parts] = file.split(`\n${'-'.repeat(80)}\n\n`);
    return parts.map((part) => {
        const end = part.indexOf('\n');
        return { name: part.slice(0, end).replace(/\), .*$/, ')'), text: part.trim() };
    });
}
