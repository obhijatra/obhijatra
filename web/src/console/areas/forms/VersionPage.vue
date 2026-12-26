<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { call } from '@/lib/api/client';
import { formatBytes, formatDateTime, formatList } from '@/lib/i18n';
import Disclosure from '@/fill/parts/Disclosure.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { iconCheckCircle, iconDownload, iconPlayArrow } from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import ListRow from '@/ui/ListRow.vue';
import PageHeader from '@/ui/PageHeader.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import { useTitle } from '../../title';
import { partOf } from './parts';
import { iconOf } from './files';
import { useForm, versionText } from './form';
import { groupName, grouped } from './notes';
import NoteList from './NoteList.vue';
import { kept } from './save';
import { questionsIn } from './schema';
import { f } from './words';

// One published version: who published it and why, and everything it is made of, to download.
const { form, above, at } = useForm();
const id = useRoute().params['version'] as string;
const state = useAsync((signal) =>
    call('GET /api/v1/forms/{form}/versions/{version}', { path: { form: form.id, version: id }, signal }),
);
const version = computed(() => state.data?.version);
const title = computed(() => f('version_name', { version: versionText(version.value?.version) }));
useTitle(() => (version.value ? title.value : ''));
const notes = computed(() => grouped(version.value ? kept(version.value.converter) : []));
const contents = computed(() => {
    const schema = state.data?.schema;
    const n = questionsIn(schema ?? null).length;
    return schema && schema.languages.length > 1
        ? f('contents_languages', { n, languages: formatList([...schema.languages]) })
        : f('contents', { n });
});
const part = (...names: string[]) => partOf(form.id, id, ...names);
</script>

<template>
    <AsyncView :of="state" :lines="8">
        <template v-if="state.data && version">
            <PageHeader :title="title" :note="contents" :above="above()">
                <template #actions>
                    <StatusChip v-if="id === form.version_id" tone="success" :icon="iconCheckCircle" filled>
                        {{ f('in_use') }}
                    </StatusChip>
                    <Button :icon="iconPlayArrow" :to="at('versions', id, 'try')">{{ f('try_do') }}</Button>
                </template>
            </PageHeader>
            <PageSection :heading="f('published')">
                <p>
                    {{
                        f('published_when', {
                            when: formatDateTime(version.published_at),
                            name: version.published_by,
                        })
                    }}
                </p>
                <p v-if="version.notes" class="version-notes">{{ version.notes }}</p>
            </PageSection>
            <PageSection :heading="f('downloads')" :text="f('downloads_text')">
                <ul class="ui-list">
                    <ListRow
                        v-if="version.source"
                        :icon="iconOf('x.csv')"
                        :title="f('spreadsheet_file')"
                        :note="version.source_name"
                    >
                        <template #end>
                            <IconButton
                                :icon="iconDownload"
                                :href="part('source')"
                                :label="f('download_what', { name: f('spreadsheet_file') })"
                                download
                            />
                        </template>
                    </ListRow>
                    <ListRow
                        :icon="iconOf('')"
                        :title="f('xform_name')"
                        :note="f('xform_about', { size: formatBytes(version.xform_size) })"
                    >
                        <template #end>
                            <IconButton
                                :icon="iconDownload"
                                :href="part('xform')"
                                :label="f('download_what', { name: f('xform_name') })"
                                download
                            />
                        </template>
                    </ListRow>
                    <ListRow
                        v-for="x in state.data.files"
                        :key="x.name"
                        :icon="iconOf(x.name)"
                        :title="x.name"
                        :note="x.list ? f('file_shared') : formatBytes(x.size ?? 0)"
                    >
                        <template v-if="!x.list" #end>
                            <IconButton
                                :icon="iconDownload"
                                :href="part('files', x.name)"
                                :label="f('download_what', { name: x.name })"
                                download
                            />
                        </template>
                    </ListRow>
                </ul>
            </PageSection>
            <PageSection v-if="notes.length" :heading="f('converter_said')" :text="f('converter_said_text')">
                <Disclosure
                    v-for="{ group, lines } in notes"
                    :key="group"
                    :label="f('group_count', { group: groupName(group), n: lines.length })"
                >
                    <NoteList
                        :tone="group === 'warning' ? 'warning' : 'plain'"
                        :label="groupName(group)"
                        :lines="lines"
                    />
                </Disclosure>
            </PageSection>
        </template>
    </AsyncView>
</template>

<style>
.version-notes {
    white-space: pre-line;
}
</style>
