# Engine touchpoints

Every JavaRosa class that Obhijatra's code uses. JavaRosa is ODK's form engine; Obhijatra uses it unmodified from Maven Central (ADR-18 D2). Only the Kotlin and Java code in `android/engine/javarosa/src` may use it, and only `android/engine/javarosa/build.gradle.kts` may ask for it; the rest of the app talks to the facade in `android/engine/api`.

`tools/ci/check_engine_boundary.py` (part of a required check; the import and touchpoint parts of test plan CF-07) fails if:

- any other Kotlin, Java or Gradle file names JavaRosa's package in a way its text shows (an import, a full name, a string, a resource path, an escape or a comment), or any other build file or version catalogue asks for the JavaRosa library;
- `android/engine/javarosa/build.gradle.kts` could hand JavaRosa to other modules. The check reads the whole file, comments and quoted text included. JavaRosa may appear only as `implementation("org.getodk:javarosa")`, and its package never. Apart from `api(project(":engine:api"))` and Gradle's package name `org.gradle.api`, the letters "api" and "elements" and the word `extendsFrom` may not appear in any letter case, even inside longer names. The file may not reach other projects or pull in build logic from elsewhere (`rootProject`, `subprojects`, `allprojects`, `project`, `apply(...)` and similar);
- the module's own Kotlin and Java code (in `src`, except the tests in `src/test`) uses a JavaRosa class missing from the checked table below, or the table lists a class no longer used;
- a copy of either public test form that the engine tests download is in the repository (CLAUDE.md rule 8).

It reads text, so it cannot see a name put together while the app runs, or build logic in another file (the root build file, settings or a build-logic plug-in) that changes this module. Its known gaps are listed at the top of the script. The complete check, on what every other project and build variant actually resolves, is the build's `engineBoundaryGate` (`android/build-logic`, Wave 1 step 2); this text check stays as the early warning.

**Rule for `android/engine/javarosa`:** name every JavaRosa type explicitly (no inferred JavaRosa types), so that the imports are the full list. This step checks classes only; methods and a check on compiled code come with S-18-2 (Wave 1 step 6), and the build's `javaRosaPin` gate (Wave 1 step 2) checks that JavaRosa is pinned with `strictly` and ships at exactly that version.

Read against JavaRosa 7.0.1 (tag `v7.0.1`, commit `297297fe3c23`) on 18 December 2026. JavaRosa 7.0.0 (ODK Collect's pin, also tested in CI) differs from 7.0.1 only in its build file, its Gradle wrapper and one test (GitHub's comparison of `v7.0.0...v7.0.1`, read 18 December 2026), so the same classes apply.

## Documented plug-in points (JavaRosa's `PLUGINS.md` at v7.0.1)

Not used yet. ADR-18 D2.2 allows these without further review; anything else must be listed in the checked table.

| Plug-in point | JavaRosa API | Used by Obhijatra |
|---|---|---|
| Parse | `XFormParser#addProcessor`, `FormDef#getExtras`; `IXFormParserFactory` with `XFormUtils.setXFormParserFactory` | Not yet |
| Finalisation | `FormEntryController#addPostProcessor`, `FormEntryModel#getExtras` | Not yet |
| Instance | `ExternalInstanceParser#addInstanceProvider`, `ExternalInstanceParser#addFileInstanceParser`; `ExternalInstanceParserFactory` with `XFormUtils.setExternalInstanceParserFactory` | Not yet |
| Function | `FormEntryController#addFunctionHandler` | Not yet |
| Predicate evaluation | `FormEntryController#addFilterStrategy` | Not yet |

## Classes in use (checked by CI)

<!-- touchpoints:begin -->
| Class | What Obhijatra uses it for | Since |
|---|---|---|
| `org.javarosa.core.model.Constants` | Question control types: select one, select multiple, input | Wave 1 step 1 |
| `org.javarosa.core.model.FormDef` | The parsed form; `initialize(true, …)` starts a new, empty record | Wave 1 step 1 |
| `org.javarosa.core.model.FormIndex` | The current position in the form; `getReference()` | Wave 1 step 1 |
| `org.javarosa.core.model.SelectChoice` | A question's choices; `getValue()`, `selection()` | Wave 1 step 1 |
| `org.javarosa.core.model.data.SelectOneData` | A select-one answer | Wave 1 step 1 |
| `org.javarosa.core.model.data.helper.Selection` | The chosen item inside a select-one answer | Wave 1 step 1 |
| `org.javarosa.core.model.instance.InstanceInitializationFactory` | Passed to `FormDef.initialize` | Wave 1 step 1 |
| `org.javarosa.core.model.instance.TreeReference` | A position's form path, `toString(false)` (no repeat positions) | Wave 1 step 1 |
| `org.javarosa.core.services.IPropertyManager` | Implemented by `NoDeviceProperties`, which gives forms no device details (empty `deviceid`, `phonenumber` and other `jr:preload="property"` values) | Wave 1 step 1 |
| `org.javarosa.core.services.PropertyManager` | `setPropertyManager(NoDeviceProperties)`, once per process; JavaRosa's default needs a storage factory, which Obhijatra does not set | Wave 1 step 1 |
| `org.javarosa.core.services.properties.IPropertyRules` | Named in `IPropertyManager`'s methods; `NoDeviceProperties` keeps no rules | Wave 1 step 1 |
| `org.javarosa.form.api.FormEntryController` | `stepToNextEvent`, `stepToPreviousEvent`, `answerQuestion`; its event and answer codes | Wave 1 step 1 |
| `org.javarosa.form.api.FormEntryModel` | `getFormIndex`, `getEvent`, `getQuestionPrompt` | Wave 1 step 1 |
| `org.javarosa.form.api.FormEntryPrompt` | `getControlType`, `getSelectChoices`, `isRequired`, `isReadOnly` | Wave 1 step 1 |
| `org.javarosa.model.xform.XFormsModule` | `registerModule()`, once per process | Wave 1 step 1 |
| `org.javarosa.xform.parse.XFormParseException` | A parse failure, reported as the refusal `NOT_AN_XFORM` | Wave 1 step 1 |
| `org.javarosa.xform.parse.XFormParser` | Its nested `ParseException`, reported as `NOT_AN_XFORM` | Wave 1 step 1 |
| `org.javarosa.xform.util.XFormUtils` | `getFormFromInputStream` (reads the bytes as UTF-8) | Wave 1 step 1 |
<!-- touchpoints:end -->
