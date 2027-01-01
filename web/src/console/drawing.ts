// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type QrShape, qrShape } from '@/ui/qr';

// Pictures to take along: into a poster, a report or a presentation.

type Pen = CanvasRenderingContext2D;

export async function picture(width: number, height: number, draw: (pen: Pen) => void): Promise<Blob> {
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const pen = canvas.getContext('2d');
    if (!pen) throw new Error('No canvas');
    draw(pen);
    return await new Promise((done, failed) =>
        canvas.toBlob((b) => (b ? done(b) : failed(new Error('No picture'))), 'image/png'),
    );
}

/** The colours of the light scheme, whatever the page around looks like. */
export function lightColours(...names: string[]): string[] {
    const box = document.createElement('div');
    box.dataset['kdsScheme'] = 'light';
    document.body.append(box);
    const style = getComputedStyle(box);
    const found = names.map((n) => style.getPropertyValue(`--kds-color-${n}`).trim());
    box.remove();
    return found;
}

function shapeOf(text: string): QrShape {
    const shape = qrShape(text);
    if (!shape) throw new Error('Too long for a code');
    return shape;
}

/** A QR code with sharp edges, large enough for a poster. */
export function qrPicture(text: string): Promise<Blob> {
    const { side, path } = shapeOf(text);
    const scale = Math.ceil(1600 / side);
    const [light, dark] = lightColours('qr-light', 'qr-dark');
    return picture(side * scale, side * scale, (pen) => {
        pen.fillStyle = light!;
        pen.fillRect(0, 0, side * scale, side * scale);
        pen.scale(scale, scale);
        pen.fillStyle = dark!;
        pen.fill(new Path2D(path));
    });
}

/** The same as a drawing without a size of its own, for whoever makes the poster. */
export function qrDrawing(text: string): Blob {
    const { side, path } = shapeOf(text);
    const [light, dark] = lightColours('qr-light', 'qr-dark');
    return new Blob(
        [
            `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${side} ${side}" shape-rendering="crispEdges">`,
            `<path fill="${light}" d="M0 0h${side}v${side}H0z"/><path fill="${dark}" d="${path}"/></svg>`,
        ],
        { type: 'image/svg+xml' },
    );
}
