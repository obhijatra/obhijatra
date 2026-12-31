// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Collects everything the form converter needs into web/public/tools/converter-<hash>/, from where
// our own server serves it. Nothing is loaded from elsewhere when the website runs.
//
//   node converter/build.mjs          build unless nothing changed since the last build
//   node converter/build.mjs --force  build anyway
//
// Every file from outside is compared with its fingerprint in bundle.json before it is used.

import { createHash } from 'node:crypto';
import { existsSync } from 'node:fs';
import { mkdir, readFile, readdir, rename, rm, writeFile } from 'node:fs/promises';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { gzipSync } from 'node:zlib';

const here = dirname(fileURLToPath(import.meta.url));
const pyodideDir = join(here, '../web/node_modules/pyodide');
const cacheDir = join(here, '.cache');
const toolsDir = join(here, '../web/public/tools');
const manifestPath = join(here, '.build/manifest.json');
const languages = ['en', 'bn'];
const wordingPath = (language) => join(here, `../strings/converter.${language}.json`);
const noticesPath = join(here, '../THIRD-PARTY-NOTICES.txt');
const site = '/build/site';

const sha256 = (bytes) => createHash('sha256').update(bytes).digest('hex');

/** Build the bundle when needed and return its manifest: the folder's address and its files. */
export async function buildConverter({ force = false, log = () => {} } = {}) {
    const bundle = JSON.parse(await readFile(join(here, 'bundle.json'), 'utf8'));
    const inputs = await hashOfInputs();
    const last = await readManifest();
    if (!force && last?.inputs === inputs && existsSync(join(toolsDir, last.folder))) return last;

    log('Checking the files the converter is made of');
    const pyodideFiles = await readPyodide(bundle.pyodide);
    const wheels = [];
    for (const wheel of bundle.wheels) wheels.push({ ...wheel, content: await readWheel(wheel, log) });

    log('Compiling the Python code');
    const made = await runPython(bundle, wheels);
    const files = {
        'pyodide.mjs': pyodideFiles['pyodide.mjs'],
        'pyodide.asm.mjs': pyodideFiles['pyodide.asm.mjs'],
        // Our server sends files as they are. This one shrinks to a third, and the worker unpacks it.
        'pyodide.asm.wasm.gz': gzipSync(pyodideFiles['pyodide.asm.wasm'], {
            level: 9,
        }),
        'python_stdlib.zip': pyodideFiles['python_stdlib.zip'],
        ...made,
    };
    const hash = createHash('sha256');
    for (const name of Object.keys(files).sort()) hash.update(`${name}\0${sha256(files[name])}\n`);
    const folder = `converter-${hash.digest('hex').slice(0, 12)}`;
    await writeBundle(folder, files);
    const manifest = {
        inputs,
        folder,
        files: Object.fromEntries(Object.entries(files).map(([name, content]) => [name, content.length])),
    };
    await mkdir(dirname(manifestPath), { recursive: true });
    await writeFile(manifestPath, `${JSON.stringify(manifest, null, 4)}\n`);
    log(`Wrote web/public/tools/${folder}`);
    return manifest;
}

/** The manifest of the last build, or null when the converter has not been built here. */
export async function readManifest() {
    try {
        return JSON.parse(await readFile(manifestPath, 'utf8'));
    } catch (error) {
        if (error.code === 'ENOENT') return null;
        throw error;
    }
}

async function hashOfInputs() {
    const hash = createHash('sha256');
    const names = ['build.mjs', 'bundle.json', ...(await listFiles(join(here, 'python')))];
    names.push(relative(here, noticesPath));
    for (const language of languages) names.push(relative(here, wordingPath(language)));
    for (const name of names.sort()) hash.update(`${name}\0${sha256(await readFile(join(here, name)))}\n`);
    return hash.digest('hex');
}

async function listFiles(root) {
    const entries = await readdir(root, {
        recursive: true,
        withFileTypes: true,
    });
    return entries
        .filter((entry) => entry.isFile() && entry.name.endsWith('.py'))
        .map((entry) => relative(here, join(entry.parentPath, entry.name)));
}

async function readPyodide(pins) {
    const files = {};
    for (const [name, expected] of Object.entries(pins.files)) {
        const content = await readFile(join(pyodideDir, name));
        if (sha256(content) !== expected) throw new Error(`Pyodide's ${name} is not the file we pinned`);
        files[name] = content;
    }
    return files;
}

async function readWheel(wheel, log) {
    const path = join(cacheDir, wheel.url.slice(wheel.url.lastIndexOf('/') + 1));
    let content = existsSync(path) ? await readFile(path) : null;
    if (!content || sha256(content) !== wheel.sha256) {
        log(`Downloading ${wheel.name} ${wheel.version}`);
        content = await download(wheel);
        await mkdir(cacheDir, { recursive: true });
        await writeFile(`${path}.part`, content);
        await rename(`${path}.part`, path);
    }
    return content;
}

async function download(wheel) {
    const response = await fetch(wheel.url, {
        signal: AbortSignal.timeout(120_000),
    });
    if (!response.ok) throw new Error(`${wheel.name}: the download answered ${response.status}`);
    const content = Buffer.from(await response.arrayBuffer());
    if (content.length !== wheel.bytes || sha256(content) !== wheel.sha256) {
        throw new Error(`${wheel.name} ${wheel.version} is not the file we pinned`);
    }
    return content;
}

/** Run the packing and the template scripts in the same Python that the browser will use. */
async function runPython(bundle, wheels) {
    const { loadPyodide } = await import(pathToFileURL(join(pyodideDir, 'pyodide.mjs')).href);
    const python = await loadPyodide({
        indexURL: `${pyodideDir}/`,
        env: { PYTHONHASHSEED: '0', HOME: '/' },
    });
    for (const wheel of wheels) {
        python.unpackArchive(new Uint8Array(wheel.content), 'wheel', {
            extractDir: site,
        });
    }
    for (const name of await listFiles(join(here, 'python'))) {
        // The package goes into the bundle, the scripts beside it only run now.
        const inside = name.replace(/^python\//, '');
        const target = `${inside.includes('/') ? site : '/build/scripts'}/${inside}`;
        python.FS.mkdirTree(dirname(target));
        python.FS.writeFile(target, new Uint8Array(await readFile(join(here, name))));
    }
    const wording = {};
    for (const language of languages) {
        wording[language] = JSON.parse(await readFile(wordingPath(language), 'utf8'));
    }
    const locals = python.toPy({ left_out: bundle.leftOut, site, wording });
    const result = python.runPython(
        `
import sys
sys.dont_write_bytecode = True
sys.path[:0] = [site, "/build/scripts"]
import pack, templates
{"python.zip": pack.pack(site, left_out), **templates.build(wording)}
`,
        { locals, globals: python.toPy({}) },
    );
    const files = result.toJs({ dict_converter: Object.fromEntries });
    result.destroy();
    files['licences.txt'] = licences(bundle, python, await readFile(noticesPath, 'utf8'));
    return Object.fromEntries(Object.entries(files).map(([name, content]) => [name, Buffer.from(content)]));
}

function licences(bundle, python, notices) {
    const { pyodide } = bundle;
    const parts = [
        `The form converter is made of these programs, each under its own licence.\n`,
        `Pyodide ${pyodide.version} (${pyodide.licence}), unmodified. It contains CPython ${pyodide.python}` +
            ` (PSF-2.0) and other libraries.\nSource: ${pyodide.source}\n` +
            `Licence: ${pyodide.source.replace('/tree/', '/blob/')}/LICENSE\n`,
    ];
    for (const wheel of bundle.wheels) {
        const folder = `${site}/${wheel.name}-${wheel.version}.dist-info`;
        const texts = python.runPython(
            `
import pathlib
"\\n".join(p.read_text("utf-8") for p in sorted(pathlib.Path(${JSON.stringify(folder)}).rglob("LICEN*")) if p.is_file())
`,
        );
        if (!texts) throw new Error(`${wheel.name}: its licence text is missing`);
        parts.push(
            `${wheel.name} ${wheel.version} (${wheel.licence}), compiled from the published files.\n` +
                `Source: ${wheel.source}\n\n${texts}` +
                (wheel.alsoHolds ?? []).map((part) => `\nIt also holds ${noticeOf(notices, part)}\n`).join(''),
        );
    }
    return parts.join(`\n${'-'.repeat(80)}\n\n`);
}

/** One section of THIRD-PARTY-NOTICES.txt, for what a package took from others without a text of its own. */
function noticeOf(notices, title) {
    const line = '='.repeat(80);
    const section = notices.split(`\n${line}\n${title}\n${line}\n`)[1];
    if (!section) throw new Error(`THIRD-PARTY-NOTICES.txt has no section "${title}"`);
    return `${title}:\n\n${section.split(`\n${line}\n`)[0].trim()}`;
}

async function writeBundle(folder, files) {
    await mkdir(toolsDir, { recursive: true });
    for (const name of await readdir(toolsDir)) {
        if (name.startsWith('converter-')) await rm(join(toolsDir, name), { recursive: true });
    }
    const target = join(toolsDir, `${folder}.part`);
    await mkdir(target);
    for (const [name, content] of Object.entries(files)) await writeFile(join(target, name), content);
    await rename(target, join(toolsDir, folder));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
    await buildConverter({
        force: process.argv.includes('--force'),
        log: console.log,
    });
}
