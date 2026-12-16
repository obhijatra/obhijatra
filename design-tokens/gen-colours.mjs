// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
//
// Obhijatra colour generator (spike S-16-1; ADR-16 D3.1 and D3.2, kept by ADR-18).
//
// Plain English: makes the four colour schemes (light, dark, light-hc, dark-hc) from ONE brand
// colour, the "seed" in colour-seed.json, with Google's free Material Color Utilities library
// (Apache-2.0). Nobody picks the colours by hand: change the seed and the generator works out
// every colour role again. It writes them to src/color/<scheme>.tokens.json, which Style
// Dictionary (build.mjs) then turns into the Compose, Android and CSS outputs.
//
// Usage (from design-tokens/, after `npm ci --ignore-scripts`):
//   node gen-colours.mjs              writes src/color/<scheme>.tokens.json from colour-seed.json
//   node gen-colours.mjs --check      writes nothing; exits 1 if src/color/ differs from what
//                                     the seed gives (used by CI, so hand edits are caught)
//   --seed-file FILE                  another seed file (default: colour-seed.json)
//   --colours DIR                     another colour folder (default: src/color)
//
// Settings, exactly as ADR-16 D3.1: @material/material-color-utilities 0.4.0, variant
// TonalSpot, colour spec 2021, contrast level 0.0 (standard) and 1.0 (high), light and dark.
// success and warning (ADR-16 D3.2) come from fixed green and amber source colours harmonised
// to the seed with Blend.harmonize; they reuse MCU's own "error" role rules (same tones and
// contrast curves) through a second DynamicScheme whose error palette is that colour.
// This is the mock-up kit's tools/gen-colours.mjs (16 December 2026) with the same maths; it
// writes DTCG token files instead of CSS.

import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = fileURLToPath(new URL('.', import.meta.url));
const MCU_NAME = '@material/material-color-utilities';
const MCU_VERSION = '0.4.0';

// MCU 0.4.0 as published on npm has relative imports without the ".js" ending (for example
// scheme/scheme_tonal_spot.js imports '../dynamiccolor/dynamic_scheme'). Bundlers accept that;
// Node's module loader does not. This hook retries such imports, inside MCU only, with ".js"
// added. It changes no library code.
registerHooks({
  resolve(specifier, context, nextResolve) {
    try {
      return nextResolve(specifier, context);
    } catch (error) {
      const insideMcu = (context.parentURL ?? '').includes(`/node_modules/${MCU_NAME}/`);
      if (error?.code === 'ERR_MODULE_NOT_FOUND' && insideMcu && specifier.startsWith('.') && !specifier.endsWith('.js')) {
        return nextResolve(`${specifier}.js`, context);
      }
      throw error;
    }
  },
});

const installed = JSON.parse(readFileSync(join(HERE, 'node_modules', MCU_NAME, 'package.json'), 'utf8')).version;
if (installed !== MCU_VERSION) {
  fail(2, `${MCU_NAME} ${installed} is installed, but ADR-16 D3.1 fixes ${MCU_VERSION}; run npm ci`);
}
const { Hct, SchemeTonalSpot, DynamicScheme, TonalPalette, Blend, Variant, argbFromHex, hexFromArgb } =
  await import(MCU_NAME);

function fail(status, message) {
  console.error(`gen-colours: ${message}`);
  process.exit(status);
}

function option(name, fallback) {
  const index = process.argv.indexOf(name);
  if (index < 0) return fallback;
  const value = process.argv[index + 1];
  if (!value || value.startsWith('--')) fail(2, `${name} needs a value`);
  return resolve(value);
}

const known = new Set(['--check', '--seed-file', '--colours']);
for (const arg of process.argv.slice(2)) {
  if (arg.startsWith('--') && !known.has(arg)) fail(2, `unknown option ${arg}`);
}
const CHECK = process.argv.includes('--check');
const SEED_FILE = option('--seed-file', join(HERE, 'colour-seed.json'));
const COLOURS = option('--colours', join(HERE, 'src', 'color'));

// ------------------------------------------------------------------ the seed file
const HEX = /^#[0-9A-Fa-f]{6}$/;
let input;
try {
  input = JSON.parse(readFileSync(SEED_FILE, 'utf8'));
} catch (error) {
  fail(2, `cannot read ${SEED_FILE}: ${error.message}`);
}
for (const key of Object.keys(input)) {
  if (!['about', 'seed', 'successSource', 'warningSource'].includes(key)) fail(2, `unknown key "${key}" in ${SEED_FILE}`);
}
for (const key of ['seed', 'successSource', 'warningSource']) {
  if (typeof input[key] !== 'string' || !HEX.test(input[key])) {
    fail(2, `"${key}" in ${SEED_FILE} must be a colour like "#1B6E8C"`);
  }
}

// ------------------------------------------------------------------ generation (ADR-16 D3.1)
const seedArgb = argbFromHex(input.seed);
const seedHct = Hct.fromInt(seedArgb);
const successArgb = Blend.harmonize(argbFromHex(input.successSource), seedArgb);
const warningArgb = Blend.harmonize(argbFromHex(input.warningSource), seedArgb);

const SCHEMES = [
  { name: 'light', isDark: false, contrast: 0.0 },
  { name: 'dark', isDark: true, contrast: 0.0 },
  { name: 'light-hc', isDark: false, contrast: 1.0 },
  { name: 'dark-hc', isDark: true, contrast: 1.0 },
];

// The roles shipped (ADR-16 D3.2, YAGNI subset): token name and MCU getter, in output order.
const MATERIAL_ROLES = [
  ['primary', 'primary'],
  ['on-primary', 'onPrimary'],
  ['primary-container', 'primaryContainer'],
  ['on-primary-container', 'onPrimaryContainer'],
  ['secondary-container', 'secondaryContainer'],
  ['on-secondary-container', 'onSecondaryContainer'],
  ['surface', 'surface'],
  ['surface-container-low', 'surfaceContainerLow'],
  ['surface-container', 'surfaceContainer'],
  ['surface-container-high', 'surfaceContainerHigh'],
  ['on-surface', 'onSurface'],
  ['on-surface-variant', 'onSurfaceVariant'],
  ['outline', 'outline'],
  ['outline-variant', 'outlineVariant'],
  ['error', 'error'],
  ['on-error', 'onError'],
  ['error-container', 'errorContainer'],
  ['on-error-container', 'onErrorContainer'],
  ['inverse-surface', 'inverseSurface'],
  ['inverse-on-surface', 'inverseOnSurface'],
  ['scrim', 'scrim'],
];

function harmonisedRoles(base, scheme, argb, prefix) {
  const s = new DynamicScheme({
    sourceColorHct: seedHct,
    variant: Variant.TONAL_SPOT,
    contrastLevel: scheme.contrast,
    isDark: scheme.isDark,
    specVersion: '2021',
    primaryPalette: base.primaryPalette,
    secondaryPalette: base.secondaryPalette,
    tertiaryPalette: base.tertiaryPalette,
    neutralPalette: base.neutralPalette,
    neutralVariantPalette: base.neutralVariantPalette,
    errorPalette: TonalPalette.fromInt(argb),
  });
  return [
    [prefix, s.error],
    [`on-${prefix}`, s.onError],
    [`${prefix}-container`, s.errorContainer],
    [`on-${prefix}-container`, s.onErrorContainer],
  ];
}

const files = new Map();
for (const scheme of SCHEMES) {
  const base = new SchemeTonalSpot(seedHct, scheme.isDark, scheme.contrast, '2021');
  const roles = [
    ...MATERIAL_ROLES.map(([name, getter]) => [name, base[getter]]),
    ...harmonisedRoles(base, scheme, successArgb, 'success'),
    ...harmonisedRoles(base, scheme, warningArgb, 'warning'),
  ];
  const color = {};
  for (const [name, argb] of roles) {
    color[name] = { $value: hexFromArgb(argb).toUpperCase(), $type: 'color' };
  }
  files.set(`${scheme.name}.tokens.json`, `${JSON.stringify({ color }, null, 2)}\n`);
}

const summary =
  `seed ${input.seed.toUpperCase()} (HCT hue ${seedHct.hue.toFixed(1)}, chroma ${seedHct.chroma.toFixed(1)}, ` +
  `tone ${seedHct.tone.toFixed(1)}); success ${input.successSource.toUpperCase()} -> ` +
  `${hexFromArgb(successArgb).toUpperCase()}; warning ${input.warningSource.toUpperCase()} -> ` +
  `${hexFromArgb(warningArgb).toUpperCase()}; MCU ${MCU_VERSION} TonalSpot, spec 2021, contrast 0.0/1.0`;

// ------------------------------------------------------------------ write, or check
if (!CHECK) {
  for (const [name, text] of files) writeFileSync(join(COLOURS, name), text);
  console.log(`Wrote ${files.size} colour files into ${COLOURS}: ${summary}.`);
  process.exit(0);
}

const problems = [];
const present = existsSync(COLOURS) ? readdirSync(COLOURS).filter((name) => name.endsWith('.json')) : [];
for (const name of present) {
  if (!files.has(name)) problems.push(`${name}: not made by the generator (only ${[...files.keys()].join(', ')} are)`);
}
for (const [name, expected] of files) {
  const path = join(COLOURS, name);
  if (!existsSync(path)) {
    problems.push(`${name}: missing`);
    continue;
  }
  const actual = readFileSync(path, 'utf8');
  if (actual === expected) continue;
  const scheme = name.replace('.tokens.json', '');
  let found = false;
  try {
    const want = JSON.parse(expected).color;
    const got = JSON.parse(actual).color ?? {};
    for (const role of new Set([...Object.keys(want), ...Object.keys(got)])) {
      const a = got[role]?.$value;
      const b = want[role]?.$value;
      if (a !== b) {
        found = true;
        problems.push(`${scheme}: ${role} is ${a ?? '(missing)'} in ${name}, but the seed gives ${b ?? '(no such role)'}`);
      }
    }
  } catch (error) {
    problems.push(`${name}: not valid JSON (${error.message})`);
    found = true;
  }
  if (!found) problems.push(`${name}: same colours but different layout; run \`npm run build\``);
}

if (problems.length) {
  console.log(`FAIL: src/color/ is not what the generator gives for ${summary}.`);
  for (const problem of problems) console.log(`- ${problem}`);
  console.log('Colours are not set by hand (ADR-16 D3.2): change colour-seed.json, then run `npm run build`.');
  process.exit(1);
}
console.log(`PASS: all ${files.size} colour files equal the generator's output for ${summary}.`);
