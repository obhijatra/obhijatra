// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LiveWord } from '@/lib/api/types.gen';
import { inCloud } from '@/polls/results/cloud';
import { lightColours, picture } from '../../drawing';

// A picture to take along into a report or a presentation.

interface Placed {
    text: string;
    font: string;
    colour: string;
    width: number;
    size: number;
}

/** Breaks words into lines that are at most `room` wide. */
function linesOf(words: readonly Placed[], room: number, gap: number): Placed[][] {
    const lines: Placed[][] = [];
    let used = Infinity;
    for (const x of words) {
        if (used + gap + x.width > room) {
            lines.push([]);
            used = -gap;
        }
        lines.at(-1)!.push(x);
        used += gap + x.width;
    }
    return lines;
}

/** A word cloud as the screen in the room shows it, in the form of a slide. */
export async function cloudPicture(title: string, words: readonly LiveWord[]): Promise<Blob> {
    await document.fonts.ready;
    const [width, height, edge] = [1920, 1080, 96];
    const [paper, ink, quiet, strong] = lightColours(
        'surface',
        'on-surface',
        'on-surface-variant',
        'primary',
    );
    const family = getComputedStyle(document.body).fontFamily;
    const colours = { top: strong!, mid: ink!, low: quiet! };
    return picture(width, height, (pen) => {
        pen.fillStyle = paper!;
        pen.fillRect(0, 0, width, height);
        pen.textAlign = 'left';
        pen.textBaseline = 'middle';

        const heading = `600 44px ${family}`;
        pen.font = heading;
        pen.fillStyle = ink!;
        const letters = [...title];
        const name = () => (letters.length < [...title].length ? `${letters.join('')}…` : title);
        while (pen.measureText(name()).width > width - 2 * edge) letters.pop();
        pen.fillText(name(), edge, edge);

        const shown = inCloud(words, 60).sort((a, b) => a.order - b.order);
        const [top, room] = [edge + 72, height - 2 * edge - 72];
        const at = (em: number) => {
            const lines = linesOf(
                shown.map((x) => {
                    const size = em * x.size;
                    const font = `${x.tier === 'low' ? 400 : 600} ${size}px ${family}`;
                    pen.font = font;
                    return {
                        text: x.text,
                        font,
                        size,
                        colour: colours[x.tier],
                        width: pen.measureText(x.text).width,
                    };
                }),
                width - 2 * edge,
                em,
            );
            const highs = lines.map((l) => Math.max(...l.map((x) => x.size)) * 1.35);
            const fits =
                highs.reduce((sum, n) => sum + n, 0) <= room &&
                lines.every((l) => l.reduce((sum, x) => sum + x.width + em, -em) <= width - 2 * edge);
            return { lines, highs, fits };
        };
        // As large as there is room for.
        let em = 72;
        let laid = at(em);
        while (!laid.fits && em > 8) laid = at((em -= 2));

        let y = top + (room - laid.highs.reduce((sum, n) => sum + n, 0)) / 2;
        laid.lines.forEach((line, i) => {
            const high = laid.highs[i]!;
            let x = (width - line.reduce((sum, l) => sum + l.width + em, -em)) / 2;
            for (const word of line) {
                pen.font = word.font;
                pen.fillStyle = word.colour;
                pen.fillText(word.text, x, y + high / 2);
                x += word.width + em;
            }
            y += high;
        });
    });
}
