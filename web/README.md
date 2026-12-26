<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# web/

The website that the server carries. Four parts that never load each other's code: the admin website (`src/console`), the collection app (`src/collect`), public forms (`src/publicform`) and live sessions (`src/live`).

```bash
npm ci --ignore-scripts
npm run dev      # development server; expects the Go server on port 8080
npm run check    # types, lint, formatting
npm test         # unit tests
npm run build    # into server/internal/webui/dist
node scripts/size.ts    # after a build: is each page small enough? (budgets in size-budgets.json)
```

The build writes `shipped.json`: which packages each built file holds. The size check reads it, and so does the licence check (run it from the main folder after a build):

```bash
python3 tools/licencegate/server_and_web.py --web
```

A package that ships needs a licence we allow, a licence text we know word for word, and nothing unknown packed inside it. What the check cannot judge by itself goes into [`licensing/reviewed-libraries.yaml`](../licensing/reviewed-libraries.yaml), which explains how. Google and Firebase packages are refused.

`src/lib/api/types.gen.ts` is generated from the Go code; see [`server/README.md`](../server/README.md).
