<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { templateURL } from '@/converter';
import { iconDownload, iconTable } from '@/ui/icons/icons';
import Button from '@/ui/Button.vue';
import ListRow from '@/ui/ListRow.vue';
import { common } from '@/lib/i18n';
import { useProject } from '../../project';
import { EXAMPLES } from './examples';
import { f } from './words';

// The spreadsheets to start from, to download or to try out at once.
defineProps<{ try?: boolean | undefined }>();
const { at } = useProject();
</script>

<template>
    <ul class="ui-list form-examples">
        <ListRow v-for="x in EXAMPLES" :key="x.file" :icon="iconTable" :title="f(x.name)" :note="f(x.about)">
            <template v-if="templateURL(x.file)" #end>
                <Button
                    v-if="$props.try && !x.file.startsWith('blank')"
                    kind="text"
                    :to="`${at('forms', 'new')}?example=${x.file}`"
                >
                    {{ f('example_add') }}
                </Button>
                <Button
                    :icon="iconDownload"
                    :href="templateURL(x.file)!"
                    :aria-label="f('download_what', { name: f(x.name) })"
                    download
                >
                    {{ common('download') }}
                </Button>
            </template>
        </ListRow>
    </ul>
</template>

<style>
/* On a phone the buttons go below the text, which is what people have to read here. */
.form-examples .ui-row-text {
    flex-basis: 12rem;
}

.form-examples .ui-row-end {
    flex-wrap: wrap;
    justify-content: flex-end;
    max-inline-size: 100%;
}
</style>
