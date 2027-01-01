<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { Workbook } from '@/converter/types';
import { ApiError, call, send } from '@/lib/api/client';
import type { FormOut } from '@/lib/api/types.gen';
import { formatList, formatRelative } from '@/lib/i18n';
import Disclosure from '@/fill/parts/Disclosure.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconDownload, iconEdit, iconPlayArrow, iconTable } from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import ListRow from '@/ui/ListRow.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useProject } from '../../project';
import PageSection from '../../parts/PageSection.vue';
import { saveAs, saveLinked } from '../../save';
import { type Brought, holdConverter, spreadsheetOf } from './bring';
import BringBox from './BringBox.vue';
import { takeCarried, typed } from './carried';
import ChangeList from './ChangeList.vue';
import { draftOf, partOf } from './parts';
import { match, merged, namedIn, placesOf } from './files';
import FilesPanel from './FilesPanel.vue';
import { useForm, versionText } from './form';
import { groupName, grouped, toneOf } from './notes';
import NoteList from './NoteList.vue';
import { problemText } from './problems';
import PublishPanel from './PublishPanel.vue';
import { type Attached, attachedTo, isBrought, kept, saveDraft, saveFiles } from './save';
import { changesIn, questionsIn } from './schema';
import { f } from './words';

// The way to a published version: the questions, from a spreadsheet or from the screen, the files, trying out, publishing.
const context = useForm();
const { project, can, reload } = useProject();
const router = useRouter();
const box = useTemplateRef('box');
const form = computed(() => context.form);
const path = { form: form.value.id };

/** The draft, or null when there is none yet. */
const state = useAsync((signal) => draftOf(form.value.id, signal));
const versions = useAsync((signal) => call('GET /api/v1/forms/{form}/versions', { path, signal }));
const published = computed(() =>
    (versions.data ?? []).filter((v) => v.state !== 'draft').map((v) => v.version),
);
/** The version in use, to name what the draft takes out of it and to begin with its files. */
const before = useAsync(async (signal) =>
    form.value.version_id
        ? call('GET /api/v1/forms/{form}/versions/{version}', {
              path: { ...path, version: form.value.version_id },
              signal,
          })
        : null,
);
const lists = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/list-names', { path: { project: project.id }, signal }),
);

const draft = computed(() => state.data?.draft);
const notes = computed(() => grouped(draft.value ? kept(draft.value.version.converter) : []));
const changes = computed(() =>
    changesIn(state.data?.changes ?? [], draft.value?.schema ?? null, before.data?.schema ?? null),
);
/** What is new in this version, as typed so far. It outlives a new spreadsheet, and trying the form. */
const what = ref(typed.get(form.value.id) ?? '');
watch(what, (text) => typed.set(form.value.id, text));
watch(draft, (now, old) => {
    if (now && !old && !what.value) what.value = now.version.notes;
});
const contents = computed(() => {
    const schema = draft.value?.schema;
    if (!schema) return '';
    const n = questionsIn(schema).length;
    return schema.languages.length > 1
        ? f('contents_languages', { n, languages: formatList([...schema.languages]) })
        : f('contents', { n });
});

/** A draft that was changed on the screen has no spreadsheet until somebody asks for one. */
const writing = ref(false);
async function download() {
    writing.value = true;
    const release = holdConverter();
    try {
        const res = await send('GET', partOf(form.value.id, draft.value!.version.id, 'workbook'));
        saveAs(await spreadsheetOf((await res.json()) as Workbook), `${form.value.xml_form_id}.xlsx`);
    } catch (e) {
        showSnack(problemText(e));
    }
    release();
    writing.value = false;
}
/** What the next change on the screen begins with. */
const latest = computed(() => draft.value ?? before.data);
/** Null when there is nothing to go on with. */
const editable = computed(() => latest.value?.has_workbook ?? null);

/** The steps from here to the devices. A form without files, or a first version, has fewer. */
const STEPS = ['spreadsheet', 'files', 'try', 'changes', 'publish'] as const;
type Step = (typeof STEPS)[number];
const steps = computed(() =>
    STEPS.filter((s) =>
        s === 'files' ? state.data && placesOf(state.data).length : s !== 'changes' || form.value.version,
    ),
);
const step = (s: Step) => f('step', { n: steps.value.indexOf(s) + 1, name: f(`step_${s}`) });

/** A new spreadsheet keeps the files that came with the one before. */
async function save(brought: Brought, others: File[]) {
    const old = draft.value ?? before.data;
    const files = old ? attachedTo(old) : [];
    const wanted = [...namedIn(brought.xform!), ...files.map((x) => x.name)];
    const { fits, others: rest } = match(others, wanted);
    const fresh = [...fits, ...rest.map((file) => ({ name: file.name, file }))];
    const base = draft.value?.version.saved_at ?? 0;
    const saved = await saveDraft(form.value, brought, merged(files, fresh), base, what.value);
    state.set(saved);
    void context.reload();
    showSnack(f('draft_saved'));
}

async function keepFiles(files: Attached[]) {
    const { version, ...rest } = draft.value!;
    state.set(await saveFiles(form.value, { ...rest, version: { ...version, notes: what.value } }, files));
}

async function done(now: FormOut) {
    const first = !form.value.version;
    typed.delete(now.id);
    context.set(now);
    if (first) void reload();
    await router.push(`${context.at()}?published`);
}

async function discard() {
    const yes = await confirm({
        title: f('discard_title', { version: versionText(draft.value!.version.version) }),
        text: f('discard_text', { version: versionText(form.value.version) }),
        confirm: f('discard'),
        danger: true,
        work: () => call('DELETE /api/v1/forms/{form}/draft', { path }),
    });
    if (!yes) return;
    typed.delete(form.value.id);
    await context.reload();
    await router.push(context.at());
    showSnack(f('discarded'));
}

const outdated = (e: unknown) => e instanceof ApiError && e.code === 'draft_changed';

onMounted(async () => {
    const files = takeCarried(form.value.id);
    if (!files) return;
    await Promise.all([state.run(), versions.run(), before.run()]);
    const old = draft.value?.version;
    const yes =
        !old ||
        (await confirm({
            title: f('replace_title', { version: versionText(old.version) }),
            text: f('replace_text', { when: formatRelative(old.saved_at) }),
            confirm: f('replace'),
        }));
    await nextTick();
    if (yes) await box.value?.take(files);
});
</script>

<template>
    <PageHeader
        :title="f(form.version ? 'next_version' : 'draft_of', { name: form.name })"
        :note="
            draft &&
            f(state.data?.saved_by.name ? 'draft_note_by' : 'draft_note', {
                version: versionText(draft.version.version),
                when: formatRelative(draft.version.saved_at),
                name: state.data?.saved_by.name ?? '',
            })
        "
        :above="context.above()"
    />
    <AsyncView :of="state" :lines="8">
        <Banner v-if="state.data?.unfinished" tone="warning" class="c-after-head" :heading="f('unfinished')">
            {{ f('unfinished_text') }}
            <template #actions>
                <Button kind="text" :to="context.at('build')">{{ f('unfinished_do') }}</Button>
            </template>
        </Banner>
        <PageSection
            :heading="step('spreadsheet')"
            :text="editable === false ? f('edit_not') : f(draft ? 'step_spreadsheet_text' : 'step_next_text')"
        >
            <div v-if="editable">
                <Button kind="tonal" :icon="iconEdit" :to="context.at('build')">{{ f('edit') }}</Button>
            </div>
            <p v-if="editable && isBrought(latest!)" class="ui-muted">{{ f('edit_loses') }}</p>
            <template v-if="draft">
                <ul class="ui-list">
                    <ListRow
                        :icon="iconTable"
                        :title="
                            draft.version.source_name ||
                            (draft.has_workbook ? f('spreadsheet_file') : f('xform_name'))
                        "
                        :note="contents"
                    >
                        <template #end>
                            <IconButton
                                v-if="draft.has_workbook && !draft.version.source"
                                :icon="iconDownload"
                                :label="f('download_what', { name: f('spreadsheet_file') })"
                                :aria-busy="writing"
                                :disabled="writing"
                                @click="download"
                            />
                            <IconButton
                                v-else
                                :icon="iconDownload"
                                :href="
                                    partOf(
                                        form.id,
                                        draft.version.id,
                                        draft.version.source ? 'source' : 'xform',
                                    )
                                "
                                :label="f('download_what', { name: f('spreadsheet_file') })"
                                download
                                @click="saveLinked"
                            />
                        </template>
                    </ListRow>
                </ul>
                <Disclosure
                    v-for="{ group, lines } in notes"
                    :key="group"
                    :label="f('group_count', { group: groupName(group), n: lines.length })"
                    :open="group === 'error' || group === 'warning' || group === 'ignored'"
                >
                    <NoteList :tone="toneOf(group)" :label="groupName(group)" :lines="lines" />
                </Disclosure>
            </template>
            <div v-else-if="before.data?.version.source">
                <Button
                    :icon="iconDownload"
                    :href="partOf(form.id, before.data.version.id, 'source')"
                    download
                    @click="saveLinked"
                >
                    {{ f('spreadsheet_now', { version: versionText(form.version) }) }}
                </Button>
            </div>
            <BringBox
                ref="box"
                :label="f(draft ? 'spreadsheet_again' : 'spreadsheet')"
                :hint="f(draft ? 'spreadsheet_again_hint' : 'spreadsheet_hint')"
                :versions="published"
                :save="save"
            >
                <template #way-on="{ error }">
                    <Button v-if="outdated(error)" kind="text" @click="state.run()">{{
                        f('show_theirs')
                    }}</Button>
                </template>
            </BringBox>
        </PageSection>
        <template v-if="draft && state.data">
            <PageSection v-if="steps.includes('files')" :heading="step('files')" :text="f('step_files_text')">
                <FilesPanel :form="form.id" :draft="state.data" :lists="lists.data ?? []" :save="keepFiles" />
            </PageSection>
            <PageSection :heading="step('try')" :text="f('step_try_text')">
                <div>
                    <Button
                        kind="tonal"
                        :icon="iconPlayArrow"
                        :to="context.at('versions', draft.version.id, 'try')"
                    >
                        {{ f('try_do') }}
                    </Button>
                </div>
            </PageSection>
            <PageSection
                v-if="steps.includes('changes')"
                :heading="step('changes')"
                :text="f('step_changes_text', { version: versionText(form.version) })"
            >
                <ChangeList v-if="changes.length" :changes="changes" />
                <p v-else>{{ f('no_changes') }}</p>
            </PageSection>
            <PageSection :heading="step('publish')" :text="f('step_publish_text')">
                <PublishPanel
                    v-if="can('form.publish')"
                    :key="draft.version.saved_at"
                    v-model="what"
                    :form="form"
                    :draft="state.data"
                    @published="done"
                />
                <Banner v-else tone="neutral">{{ f('publish_not_you') }}</Banner>
            </PageSection>
            <PageSection
                v-if="form.version"
                :heading="f('discard')"
                :text="f('discard_text', { version: versionText(form.version) })"
            >
                <div>
                    <Button kind="danger-text" class="c-flush" @click="discard">{{ f('discard') }}</Button>
                </div>
            </PageSection>
        </template>
    </AsyncView>
</template>
