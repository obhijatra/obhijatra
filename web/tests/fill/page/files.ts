// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { FILM_BYTES } from './film';

/** The files that the test forms name: lists as text, drawn pictures, short sounds and a film. All invented. */

const HOUSE = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 200" onload="document.title='bad'">
<script>document.title = 'bad'</script>
<rect id="yard" x="8" y="120" width="304" height="72" fill="#a9c58a" stroke="#333"/>
<rect id="kitchen" x="8" y="8" width="180" height="104" fill="#e4d3b0" stroke="#333"/>
<rect id="shed" x="200" y="8" width="112" height="104" fill="#c9b8a4" stroke="#333"/>
</svg>`;

const LISTS: Record<string, string> = {
    'shops.csv': 'code,title\ns1,Corner shop\ns2,Market stall\n',
    'goods.xml':
        '<root><item><name>soap</name><label>Soap</label></item><item><name>oil</name><label>Oil</label></item></root>',
    'wells.geojson': JSON.stringify({
        type: 'FeatureCollection',
        features: [
            [90.4074, 23.7806, 'w1', 'North well'],
            [90.4099, 23.7791, 'w2', 'School well'],
        ].map(([lon, lat, id, title]) => ({
            type: 'Feature',
            id,
            geometry: { type: 'Point', coordinates: [lon, lat] },
            properties: { title, depth: '20' },
        })),
    }),
    'wards.csv': 'ward_key,ward_name,town\nn1,Lake side,north\nn2,Hill side,north\ns1,River side,south\n',
    'staff.csv': 'name,label,team\nmina,Mina,a\nraju,Raju,a\nmithu,Mithu,b\n',
    'prices.csv': 'item,price,group\nrice,60,food\noil,180,food\nsoap,35,home\n',
    'trees.csv': 'name,label,height,__version\nt1,Mango by the gate,4,1\nt2,Old jackfruit,9,3\n',
    'village.csv': 'name,label,district\nold,Old village,north\nfar,Far village,south\n',
    'places.xml':
        '<root><item><name>p1</name><label>Ferry ghat</label></item><item><name>p2</name><label>School</label></item></root>',
    'rules.xml': '<root><item><name>r1</name><label>First rule</label></item></root>',
    'crops.xml':
        '<root><item><name>rice</name><label>Rice</label></item><item><name>jute</name><label>Jute</label></item></root>',
    'house.svg': HOUSE,
};

const COLOURS = ['#8a6d3b', '#4f7a5b', '#a04e3c', '#3f6fa3', '#6a5a8c'];

/** A picture with its name written on it. */
export async function picture(name: string, width = 480, height = 320, type = 'image/png'): Promise<Blob> {
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const c = canvas.getContext('2d')!;
    c.fillStyle = COLOURS[[...name].reduce((sum, l) => sum + l.charCodeAt(0), 0) % COLOURS.length]!;
    c.fillRect(0, 0, width, height);
    c.fillStyle = 'rgb(255 255 255 / 25%)';
    c.beginPath();
    c.arc(width * 0.7, height * 0.35, height * 0.22, 0, 7);
    c.fill();
    c.fillStyle = 'white';
    c.font = `${Math.round(height / 7)}px sans-serif`;
    c.fillText(name.replace(/\..*$/, ''), width * 0.06, height * 0.9);
    return new Promise((done) => canvas.toBlob((b) => done(b!), type, 0.9));
}

/** One second of a quiet tone. */
export function sound(seconds = 1): Blob {
    const rate = 8000;
    const count = rate * seconds;
    const view = new DataView(new ArrayBuffer(44 + count));
    const text = (at: number, s: string) => [...s].forEach((l, i) => view.setUint8(at + i, l.charCodeAt(0)));
    text(0, 'RIFF');
    view.setUint32(4, 36 + count, true);
    text(8, 'WAVEfmt ');
    view.setUint32(16, 16, true);
    view.setUint16(20, 1, true);
    view.setUint16(22, 1, true);
    view.setUint32(24, rate, true);
    view.setUint32(28, rate, true);
    view.setUint16(32, 1, true);
    view.setUint16(34, 8, true);
    text(36, 'data');
    view.setUint32(40, count, true);
    for (let i = 0; i < count; i++)
        view.setUint8(44 + i, 128 + 20 * Math.sin((i * 440 * 2 * Math.PI) / rate));
    return new Blob([view.buffer], { type: 'audio/wav' });
}

/** Less than a second of green. */
export const film = (): Blob =>
    new Blob([Uint8Array.from(atob(FILM_BYTES), (c) => c.charCodeAt(0))], { type: 'video/webm' });

const cases = import.meta.glob<string>('../../../../conformance/lists/*', {
    query: '?raw',
    import: 'default',
});
const itemsets = import.meta.glob<string>('../../../../converter/samples/golden/*.csv', {
    query: '?raw',
    import: 'default',
});

/** The files of one form: those of the conformance cases for `forms/…`, ours for the rest. */
export const filesOf = (form: string) => async (name: string) => {
    if (name === 'itemsets.csv') {
        const own = Object.entries(itemsets).find(([path]) => path.includes(`${form}.`));
        if (own) return own[1]();
    }
    const shared = cases[`../../../../conformance/lists/${name}`];
    return shared && form.startsWith('forms/') ? shared() : files(name);
};

async function files(name: string): Promise<Blob | string | null> {
    if (name in LISTS) return LISTS[name]!;
    if (/\.(png|jpe?g)$/.test(name)) return /large/.test(name) ? picture(name, 960, 640) : picture(name);
    if (/\.(mp3|wav)$/.test(name)) return sound();
    if (/\.(mp4|webm)$/.test(name)) return film();
    return null;
}
