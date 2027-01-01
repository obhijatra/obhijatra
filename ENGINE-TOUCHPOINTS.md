# Engine touchpoints

Every JavaRosa class that Obhijatra's code uses. JavaRosa is ODK's form engine; Obhijatra uses it unmodified from Maven Central (ADR-18 D2). Only the Kotlin and Java code in `android/engine/javarosa/src` may use it, and only `android/engine/javarosa/build.gradle.kts` may ask for it; the rest of the app talks to the facade in `android/engine/api`.

`tools/ci/check_engine_boundary.py` (part of a required check; the import and touchpoint parts of test plan CF-07) fails if:

- any other Kotlin, Java or Gradle file names JavaRosa's package in a way its text shows (an import, a full name, a string, a resource path, an escape or a comment), or any other build file or version catalogue asks for the JavaRosa library;
- `android/engine/javarosa/build.gradle.kts` could hand JavaRosa to other modules. The check reads the whole file, comments and quoted text included. JavaRosa may appear only as `implementation("org.getodk:javarosa")`, and its package never. Apart from `api(project(":engine:api"))` and Gradle's package name `org.gradle.api`, the letters "api" and "elements" and the word `extendsFrom` may not appear in any letter case, even inside longer names. The file may not reach other projects or pull in build logic from elsewhere (`rootProject`, `subprojects`, `allprojects`, `project`, `apply(...)` and similar);
- the module's own Kotlin and Java code (in `src`, except the tests in `src/test`) uses a JavaRosa class missing from the checked table below, or the table lists a class no longer used;
- a copy of either public test form that the engine tests download is in the repository (CLAUDE.md rule 8).

It reads text, so it cannot see a name put together while the app runs, or build logic in another file (the root build file, settings or a build-logic plug-in) that changes this module. Its known gaps are listed at the top of the script. The complete check, on what every other project and build variant actually resolves, is the build's `engineBoundaryGate` (`android/build-logic`, Wave 1 step 2); this text check stays as the early warning.

**Rule for `android/engine/javarosa`:** name every JavaRosa type explicitly (no inferred JavaRosa types), so that the imports are the full list. This step checks classes only; methods and a check on compiled code come with S-18-2 (Wave 1 step 6), and the build's `javaRosaPin` gate (Wave 1 step 2) checks that JavaRosa is pinned with `strictly` and ships at exactly that version.

Read against JavaRosa 7.0.1 (tag `v7.0.1`, commit `297297fe3c23`) on 18 December 2026, and again for the full engine on 26 December 2026. JavaRosa 7.0.0 (ODK Collect's pin, also tested in CI) differs from 7.0.1 only in its build file, its Gradle wrapper and one test (GitHub's comparison of `v7.0.0...v7.0.1`, read 18 December 2026), so the same classes apply.

## Documented plug-in points (JavaRosa's `PLUGINS.md` at v7.0.1)

ADR-18 D2.2 allows these without further review; anything else must be listed in the checked table. They are reached through `FormDef`, which `FormEntryController` hands them on to: this module has no use for a `FormEntryController`, because what comes on which screen is decided here.

| Plug-in point | JavaRosa API | Used by Obhijatra |
|---|---|---|
| Parse | `XFormParser#addProcessor`, `FormDef#getExtras`; `IXFormParserFactory` with `XFormUtils.setXFormParserFactory` | No: what JavaRosa does not read of a form is read before it, by this module |
| Finalisation | `FormEntryController#addPostProcessor`, `FormEntryModel#getExtras` | No: the finished record is written by this module |
| Instance | `ExternalInstanceParser#addInstanceProvider`, `ExternalInstanceParser#addFileInstanceParser`; `ExternalInstanceParserFactory` with `XFormUtils.setExternalInstanceParserFactory` | `FormDef#addNonMainInstance` instead, with lists that this module read from what the app hands in. JavaRosa never opens a file |
| Function | `FormEntryController#addFunctionHandler` | `FormDef#addFunctionHandler`, for the functions in `OwnFunctions.kt` |
| Predicate evaluation | `FormEntryController#addFilterStrategy` | `FormDef#addFilterStrategy`, for `WatchedFilter` |

## Classes in use (checked by CI)

<!-- touchpoints:begin -->
| Class | What Obhijatra uses it for | Since |
|---|---|---|
| `org.javarosa.core.model.CompareToNodeExpression` | `parse`: whether the engine has an index for a filter, or this module goes through the list itself | Full engine, December 2026 |
| `org.javarosa.core.model.Constants` | Data types of fields: text, whole number, decimal, date, time, places and so on | Wave 1 step 1 |
| `org.javarosa.core.model.FormDef` | The empty record, its rules and their order: `getMainInstance`, `setInstance`, `initialize(false, …)`, `addTriggerable`, `finalizeTriggerables`, `triggerTriggerables`, `createNewRepeat`, `deleteRepeat`, `isRepeatRelevant`, `getEvaluationContext`, and the plug-in points above | Wave 1 step 1 |
| `org.javarosa.core.model.FormIndex` | Names an entry of a repeat when one is added or taken out | Wave 1 step 1 |
| `org.javarosa.core.model.QuickTriggerable` | What `triggerTriggerables` worked out: which rule, for which fields | Full engine, December 2026 |
| `org.javarosa.core.model.condition.ConditionAction` | What a rule decides: relevant, required, read-only | Full engine, December 2026 |
| `org.javarosa.core.model.condition.EvaluationContext` | Where a rule is worked out: `expandReference`, `resolveReference`, `rescope` | Full engine, December 2026 |
| `org.javarosa.core.model.condition.FilterStrategy` | Implemented by `WatchedFilter`, which ends a filter that takes too long | Full engine, December 2026 |
| `org.javarosa.core.model.condition.IFunctionHandler` | Implemented for functions that the engine does not have, or has in a way that could stop the app | Full engine, December 2026 |
| `org.javarosa.core.model.condition.Triggerable` | `condition` and `recalculate`: hands the rules, already read and checked, to the engine | Full engine, December 2026 |
| `org.javarosa.core.model.data.BooleanData` | A yes or no in the record | Full engine, December 2026 |
| `org.javarosa.core.model.data.DateData` | A date in the record | Full engine, December 2026 |
| `org.javarosa.core.model.data.DateTimeData` | A moment in the record; extended to keep the offset it was written with | Full engine, December 2026 |
| `org.javarosa.core.model.data.DecimalData` | A number in the record; extended to keep the way it was written | Full engine, December 2026 |
| `org.javarosa.core.model.data.GeoPointData` | A place in the record, for writing it, and for reading the places of `area()` and `distance()` | Full engine, December 2026 |
| `org.javarosa.core.model.data.GeoShapeData` | An area in the record, for writing it | Full engine, December 2026 |
| `org.javarosa.core.model.data.GeoTraceData` | A line in the record, for writing it | Full engine, December 2026 |
| `org.javarosa.core.model.data.IAnswerData` | The value of a field: `wrapData`, `getValue`, `uncast` | Full engine, December 2026 |
| `org.javarosa.core.model.data.StringData` | A text in the record or in a list | Full engine, December 2026 |
| `org.javarosa.core.model.data.TimeData` | A time of day, read as older apps write it too | Full engine, December 2026 |
| `org.javarosa.core.model.data.UncastData` | The text that a time of day, or a place, is read from | Full engine, December 2026 |
| `org.javarosa.core.model.instance.AbstractTreeElement` | What `resolveReference` gives, and what a node is in | Full engine, December 2026 |
| `org.javarosa.core.model.instance.DataInstance` | Named in the methods of the rules and filters that this module implements | Full engine, December 2026 |
| `org.javarosa.core.model.instance.FormInstance` | The record, and each list as a second one beside it | Full engine, December 2026 |
| `org.javarosa.core.model.instance.InstanceInitializationFactory` | Passed to `FormDef.initialize` | Wave 1 step 1 |
| `org.javarosa.core.model.instance.TreeElement` | A node of the record or a list; extended by `TableRoot` and `RowElement`, so that a long list is not kept as one node for each cell. Entries that a smaller number took out are nodes too: `setParent` says where they belong, but the record does not hold them. While a record or an entry begins, `setRelevant` shows what does not apply, so that the form's first answers can read it, and hides it again | Full engine, December 2026 |
| `org.javarosa.core.model.instance.TreeReference` | The place of a node in the record | Wave 1 step 1 |
| `org.javarosa.core.model.utils.DateUtils` | `parseDate`, `parseDateTime` | Full engine, December 2026 |
| `org.javarosa.core.services.IPropertyManager` | Implemented by `NoDeviceProperties`: `property()` gives a form nothing about the phone. The `jr:preload` values are filled in by this module, with what the app hands in | Wave 1 step 1 |
| `org.javarosa.core.services.PropertyManager` | `setPropertyManager(NoDeviceProperties)`; JavaRosa's default needs a storage factory, which Obhijatra does not set | Wave 1 step 1 |
| `org.javarosa.core.services.properties.IPropertyRules` | Named in `IPropertyManager`'s methods; `NoDeviceProperties` keeps no rules | Wave 1 step 1 |
| `org.javarosa.core.util.GeoUtils` | The area and the length of the way between places, once those that are missing have been left out. Its nested `LatLong` is one place | January 2027 |
| `org.javarosa.model.xform.XPathReference` | Reads a path such as `/data/hh/name` into a `TreeReference` | Full engine, December 2026 |
| `org.javarosa.xform.parse.RandomizeHelper` | The order of choices for a seed: the same as in ODK Collect | Full engine, December 2026 |
| `org.javarosa.xform.parse.XFormParseException` | A failure while reading the prepared form, reported as `form_unusable` | Wave 1 step 1 |
| `org.javarosa.xform.parse.XFormParser` | Reads the prepared form: the record, the types of its fields and its repeats, without rules, texts or lists. Its nested `ParseException` is reported as `form_unusable` | Wave 1 step 1 |
| `org.javarosa.xpath.XPathConditional` | Extended by `GuardedRule`: a rule with a time limit that notes what goes wrong; `getTriggers` gives the fields it looks at | Full engine, December 2026 |
| `org.javarosa.xpath.XPathNodeset` | The nodes that a rule or the source of a list of choices finds | Full engine, December 2026 |
| `org.javarosa.xpath.XPathParseTool` | `parseXPath`: reads a rule | Full engine, December 2026 |
| `org.javarosa.xpath.expr.XPathBoolExpr` | To see whether both halves of a filter have an index | Full engine, December 2026 |
| `org.javarosa.xpath.expr.XPathExpression` | A rule that has been read; `eval` | Full engine, December 2026 |
| `org.javarosa.xpath.expr.XPathFuncExpr` | The engine's own conversions: `unpack`, `toBoolean`, `toString`, `toDate` | Full engine, December 2026 |
| `org.javarosa.xpath.expr.XPathPathExpr` | `getReference`: the way to the entries or rows that a list is made of, with its filters, to ask for one of them alone | Full engine, December 2026 |
| `org.javarosa.xpath.parser.XPathSyntaxException` | A rule that cannot be read, reported as `form_expression` | Full engine, December 2026 |
<!-- touchpoints:end -->
