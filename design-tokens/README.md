# design-tokens/

The single source of Obhijatra's colours, text sizes, spacing, corner rounding and motion timings (its **design tokens**: named values that every screen uses instead of typing colours and sizes by hand).

## In plain English

- You change a value **once**, in `src/`, and a program called **Style Dictionary** writes it out three ways:
  - a **Kotlin object for Jetpack Compose** (the Android app's screens): `build/compose/`;
  - **Android XML colour resources** for the light and dark schemes (splash screen, system bars, notification colour): `build/android/`;
  - **CSS variables** for the admin website, later: `build/css/`.
- The generated files in `build/` are committed. On every pull request, GitHub builds them again twice and checks that all three copies are byte-for-byte identical (same SHA-256 fingerprint). So nobody can edit `build/` by hand or forget to rebuild.
- A **contrast gate** checks every text and border colour pair in all four colour schemes (light, dark, high-visibility light, high-visibility dark) against the accessibility standard WCAG 2.2: text at least 4.5:1, borders and icons at least 3:1 (ADR-16 D3.3).
- The values come unchanged from the approved mock-up kit (16 December 2026). The brand colour is still the placeholder teal-blue `#1B6E8C` until the owner chooses (OD-102).

## Files

| Path | What it is |
|---|---|
| `src/base.tokens.json` | Tokens shared by every scheme: text sizes, line heights and weights; spacing; corner radius; motion durations and easing; sizes of bars, rows, targets and icons; scrim opacity; the web font list |
| `src/color/<scheme>.tokens.json` | The 29 colour roles of one scheme (`light`, `dark`, `light-hc`, `dark-hc`), generated for the mock-ups by Material Color Utilities 0.4.0 from the seed `#1B6E8C` (ADR-16 D3.1) |
| `src/scheme/standard.tokens.json`, `src/scheme/high-visibility.tokens.json` | Named uses of the roles (status colours, tints, focus ring, link, divider, elevation surfaces, QR colours) and the high-visibility extras (2 px borders, weight-600 labels, no tinted backgrounds behind text; ADR-16 D3.6) |
| `build.mjs` | The build: one run for the shared tokens and one per scheme |
| `build/` | Generated output (do not edit) |
| `package.json`, `package-lock.json`, `.npmrc` | Style Dictionary pinned exactly (5.8.0); every package checked by its integrity hash; install scripts never run |

The checks live in `tools/designtokens/` (a protected path) and run in `.github/workflows/design-tokens.yml`.

## How to change a token

1. Edit the value in `src/`.
2. In this folder, run `npm ci --ignore-scripts` (first time only), then `npm run build`.
3. Commit both `src/` and `build/`. The pull request's checks rebuild, compare fingerprints and run the contrast gate.

When Dependabot raises a Style Dictionary update, its pull request fails the fingerprint check until someone runs step 2 on that branch and reviews what changed in `build/` (at least the version number in each file's header changes).

## Token format

- **DTCG Format Module, Second Editors' Draft (14 June 2022)** (DTCG: the W3C Design Tokens Community Group). Style Dictionary's own documentation says the newer 2025.10 format "does not have full support yet" (read 16 December 2026), so ADR-18 D13.1 lowers the pin to the draft Style Dictionary handles fully. Move to 2025.10 when Style Dictionary declares full support.
- What that means in the files: colours are hex strings (`"#146683"`); sizes are strings in `px` or `rem` (`"16px"`, `"1.25rem"`); durations are strings in `ms`; easing is four numbers; line heights and opacity use the JSON type `number`; files end in `.tokens.json` (draft section 4.2).
- References between tokens use `{color.primary}`; outputs always contain the resolved values.

## Names and units in the outputs

| Source | Compose (`DsTokens`, `DsScheme<Light/Dark/LightHc/DarkHc>`) | Android XML | CSS |
|---|---|---|---|
| `color.on-surface` `"#171C1F"` | `colorOnSurface = Color(0xff171c1f)` | `kds_color_on_surface` `#ff171c1f` | `--kds-color-on-surface: #171c1f` |
| `space.16` `"16px"` | `space16 = 16.dp` (1px = 1dp, draft section 8.2) | (not exported) | `--kds-space-16: 16px` |
| `type.title.size` `"1.25rem"` | `typeTitleSize = 20.sp` (1rem = 16sp, draft section 8.2) | (not exported) | `--kds-type-title-size: 1.25rem` |
| `type.title.line` `1.45` | `typeTitleLine = 1.45f` (multiple of the text size) | (not exported) | `1.45` |
| `type.title.weight` `600` | `FontWeight(600)` | (not exported) | `600` |
| `motion.spatial.fast` `"140ms"` | `motionSpatialFast = 140` (milliseconds) | (not exported) | `140ms` |
| `ease.standard` `[0.2, 0, 0, 1]` | `CubicBezierEasing(0.2f, 0f, 0f, 1f)` | (not exported) | `cubic-bezier(0.2, 0, 0, 1)` |

The Kotlin package is `io.github.obhijatra.app.core.designsystem.tokens`, ready for the future `:core:designsystem` module. Nothing in the app uses these files yet.

## Not here yet (on purpose)

- **Elevation shadows** (`e2`, `e3`): web only, and the draft allows one shadow per token while the mock-ups use two layers. Added with the admin website.
- **"Follow the phone" CSS blocks** (`prefers-color-scheme`, `prefers-contrast`), the CSS `color-scheme` property, the `--kds-text-scale` multiplier and `max(48px, 3rem)` for touch targets: admin-website CSS rules, not tokens.
- **Wiring into the Android build**: comes with the `:core:designsystem` module.
- Tonal palettes (ADR-16's `ref` tier): only needed if a colour role ever needs a hand-set tone.
