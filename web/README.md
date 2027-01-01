<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# web/

The website that the server carries. Five parts that never load each other's code: the admin website ([`src/console`](src/console/README.md)), the collection app ([`src/collect`](src/collect/README.md)), public forms (`src/publicform`), live sessions (`src/live`: the page for phones and the page for the big screen), and the page that explains the certificate of a server in an office without internet (`src/office`). What shows a poll, its answers and its results is in `src/polls`, which live sessions and the pages of their hosts share.

```bash
npm ci --ignore-scripts
npm run dev      # development server; expects the Go server on port 8080
npm run check    # types, lint, wording, formatting
npm run format   # puts the formatting right
npm test         # unit tests
npm run build    # into server/internal/webui/dist
npm run e2e      # the website and live sessions in a browser, against the real server (needs Go and `npx playwright install chromium`)
npm run e2e:collect   # the collection app in Chromium, Firefox and WebKit, against the real server
npm run e2e:ui   # the components and sample pages of gallery/ in a browser
npm run e2e:fill # filling in forms, in three browsers; also e2e:device, and e2e:converter in Chromium
node scripts/size.ts    # after a build: is each page small enough? (budgets in size-budgets.json)
```

`BROWSERS=firefox,webkit` in front of a browser test runs it there; without it the console and the gallery use Chromium. GitHub runs them in Chromium, Firefox and WebKit, the browser engine of Safari, and keeps pictures and traces of what fails for seven days: [`tools/ci/browsers.sh`](../tools/ci/browsers.sh) says which part runs what. The converter's own tests (`e2e:converter`) are the exception: they run in Chromium only, and refuse another browser. That a spreadsheet becomes a form in the other two is seen by the tests of the console. To repeat one part here:

```bash
(cd server && go build -o ../obhijatra ./cmd/obhijatra)    # after npm run build
tools/ci/browsers.sh test console-2-of-5 firefox
```

The build writes `shipped.json`: which packages each built file holds. The size check reads it, and so does the licence check (run it from the main folder after a build):

```bash
python3 tools/licencegate/server_and_web.py --web
```

A package that ships needs a licence we allow, a licence text we know word for word, and nothing unknown packed inside it. What the check cannot judge by itself goes into [`licensing/reviewed-libraries.yaml`](../licensing/reviewed-libraries.yaml), which explains how. Google and Firebase packages are refused.

`src/lib/api/types.gen.ts` is generated from the Go code; see [`server/README.md`](../server/README.md).
