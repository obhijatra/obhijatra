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
```

`src/lib/api/types.gen.ts` is generated from the Go code; see [`server/README.md`](../server/README.md).
