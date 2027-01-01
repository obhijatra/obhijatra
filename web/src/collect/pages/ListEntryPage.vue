<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { DeviceError, type ListItem, isCode } from '@/device';
import { formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import { iconDescription, iconEditNote } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import RecordRow from '../parts/RecordRow.vue';
import Screen from '../parts/Screen.vue';
import { aboutQuery } from '../state/about';
import { sync } from '../state/app';
import { now } from '../state/clock';
import { formsFor } from '../state/entry';
import { formName, formNote, pageOf } from '../state/forms';
import { useLive } from '../state/live';
import { draftNote, titleOf } from '../state/progress';
import { t } from '../words';

// One entry of a list: what can be done about it, what was done here already, and what is known of it.
const props = defineProps<{ list: string; row: string }>();
const page = useLive(['rows', 'forms', 'records', 'outbox'], async (vault) => {
    const { library, records, rows } = vault;
    const [item, row] = await Promise.all([
        library.one<ListItem>('list', props.list),
        rows.row(props.list, props.row),
    ]);
    if (!item || !row) throw new DeviceError('not_found');
    const all = await records.list('draft', 'final', 'sent');
    const about = all.filter((r) => r.about.includes(props.row));
    // The list decides the order; what it does not name comes after it.
    const names = [...new Set([...item.properties, ...Object.keys(row.data)])];
    return {
        row,
        facts: names.map((name) => ({ name, value: row.data[name] ?? '' })),
        offered: await formsFor(vault, item, row),
        drafts: about.filter((r) => r.state === 'draft'),
        done: about.filter((r) => r.state !== 'draft'),
        forms: new Map((await library.forms()).map((f) => [f.id, f])),
    };
});
/** The page still shows what it read before the office took the entry away. */
const gone = computed(() => isCode(page.error, 'not_found'));
const nameOf = (form: string) => {
    const found = page.data?.forms.get(form);
    return found ? formName(found) : '';
};
</script>

<template>
    <Screen :title="page.data?.row.label ?? t('entry')" :back="`/lists/${list}`">
        <AsyncView v-slot="{ data }" :of="page">
            <div class="a-page">
                <Banner v-if="data.row.version > data.row.trunk">{{ t('entry_changed_here') }}</Banner>
                <section v-if="!gone" class="a-section">
                    <h2 class="ui-title-s">{{ t('entry_forms') }}</h2>
                    <ul v-if="data.offered.length" class="ui-list">
                        <ListRow
                            v-for="f in data.offered"
                            :key="f.id"
                            v-bind="pageOf(f, aboutQuery({ list, row }))"
                            :icon="iconDescription"
                            :title="formName(f)"
                            :note="formNote(f, sync)"
                        />
                    </ul>
                    <p v-else class="ui-muted">{{ t('entry_forms_none') }}</p>
                </section>
                <section v-if="data.drafts.length || data.done.length" class="a-section">
                    <h2 class="ui-title-s">{{ t('entry_records') }}</h2>
                    <p class="ui-muted">{{ t('entry_records_text') }}</p>
                    <ul class="ui-list">
                        <ListRow
                            v-for="r in data.drafts"
                            :key="r.id"
                            :to="`/fill/draft/${r.id}`"
                            :icon="iconEditNote"
                            :title="titleOf(r)"
                            :note="draftNote(r, nameOf(r.form), now)"
                        />
                        <template v-if="sync">
                            <RecordRow
                                v-for="r in data.done"
                                :key="r.id"
                                :record="r"
                                :sync="sync"
                                :form="data.forms.get(r.form)"
                            />
                        </template>
                    </ul>
                </section>
                <section class="a-section">
                    <h2 class="ui-title-s">{{ t('entry_facts') }}</h2>
                    <p v-if="data.row.at" class="ui-muted a-entry-at">
                        {{ t('entry_changed_at', { when: formatDateTime(data.row.at) }) }}
                    </p>
                    <dl class="a-facts">
                        <template v-for="f in data.facts" :key="f.name">
                            <dt lang="en">{{ f.name }}</dt>
                            <dd>{{ f.value || '–' }}</dd>
                        </template>
                    </dl>
                </section>
            </div>
        </AsyncView>
    </Screen>
</template>

<style>
.a-entry-at {
    margin-block-end: var(--kds-space-12);
}
</style>
