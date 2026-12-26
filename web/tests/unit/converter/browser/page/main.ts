// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The page that converter.spec.ts drives. It is built like the website and served with its rules.

import { createInstance } from '@getodk/xforms-engine';
import { XlsFormConverter, type ConverterSettings } from '@/converter';

const converters = new Map<string, XlsFormConverter>();

const tools = {
    /** The converter with this name; the settings count only when it is made. */
    converter(name = 'main', settings: ConverterSettings = {}): XlsFormConverter {
        let converter = converters.get(name);
        if (!converter) converters.set(name, (converter = new XlsFormConverter(settings)));
        return converter;
    },

    async sample(name: string): Promise<File> {
        const response = await fetch(`/samples/${name}.xlsx`);
        return new File([await response.arrayBuffer()], `${name}.xlsx`);
    },

    /** Open an XForm in ODK's form engine and say what it holds. */
    async open(xform: string): Promise<{ title: string; nodes: string[] }> {
        const { root } = await createInstance(xform, {
            form: { fetchFormAttachment: (url) => Promise.resolve(attachment(url)) },
        });
        const nodes: string[] = [];
        const visit = (children: readonly unknown[]) => {
            for (const child of children as (typeof root)[]) {
                nodes.push(child.nodeType);
                const inside: unknown = child.currentState.children;
                if (Array.isArray(inside)) visit(inside);
            }
        };
        visit(root.currentState.children);
        return { title: document.title, nodes };
    },
};

const LIST =
    'name,label,code,title,team,__version,geometry\n' +
    'one,One,1,First,a,1,23.8 90.4 0 0\ntwo,Two,2,Second,b,1,23.9 90.5 0 0\n';
const XML_LIST = '<root><item><name>one</name><label>One</label></item></root>';
const PLACES =
    '{"type":"FeatureCollection","features":[{"type":"Feature","id":"one","properties":{"title":"One"},' +
    '"geometry":{"type":"Point","coordinates":[90.4,23.8]}}]}';

/** Made-up files for the forms that ask for some. */
function attachment(url: URL): Response {
    const name = url.href.toLowerCase();
    if (name.endsWith('.geojson')) {
        return new Response(PLACES, { headers: { 'content-type': 'application/geo+json' } });
    }
    if (name.endsWith('.xml')) return new Response(XML_LIST, { headers: { 'content-type': 'text/xml' } });
    return new Response(LIST, { headers: { 'content-type': 'text/csv' } });
}

declare global {
    interface Window {
        converterTools: typeof tools;
    }
}

window.converterTools = tools;
