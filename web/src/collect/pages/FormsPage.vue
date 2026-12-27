<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { FormSummary, ProjectItem, RecordSummary } from '@/device';
import { formatBytes, formatRelative, toLocalDigits } from '@/lib/i18n';
import { matches } from '@/lib/search';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import ListRow from '@/ui/ListRow.vue';
import SearchField from '@/ui/SearchField.vue';
import { iconDescription, iconDownload, iconEditNote, iconFlag, iconSync } from '@/ui/icons/icons';
import Notices from '../parts/Notices.vue';
import Screen from '../parts/Screen.vue';
import { engine, person } from '../state/app';
import { now } from '../state/clock';
import { byProject, formName, many } from '../state/forms';
import { useLive } from '../state/live';
import { draftNote, titleOf } from '../state/progress';
import { t } from '../words';

// The first page: what the office asks to correct, what was begun, and the forms.

const page = useLive(['forms', 'records', 'outbox', 'rows'], async ({ library, records }) => {
    const [site, forms, projects, drafts, sent] = await Promise.all([
        library.all('site'),
        library.forms(),
        library.all<ProjectItem>('project'),
        records.list('draft'),
        records.list('final', 'sent'),
    ]);
    return {
        /** The server has said once what there is. While the store was locked it could not. */
        told: site.length > 0,
        forms,
        projects,
        drafts,
        corrections: sent.filter((r) => r.review === 'has_issues' && r.mayCorrect),
    };
});

const search = ref('');
const shown = computed(() => {
    const { forms = [], projects = [] } = page.data ?? {};
    return byProject(
        forms.filter((f) => matches(formName(f), search.value)),
        projects,
    );
});
const nameOf = (r: RecordSummary) => {
    const form = page.data?.forms.find((f) => f.id === r.form);
    return form ? formName(form) : '';
};

function note(form: FormSummary): string {
    const parts: string[] = [];
    if (!form.ready) {
        if (form.missing > 0) return t('form_coming', { size: formatBytes(form.missing) });
        return t('form_coming_list');
    }
    if (form.item.state === 'closing') return t('form_closing');
    if (form.sealingQuestion === 'first') return t('form_keys_first');
    if (form.sealingQuestion === 'none_left') return t('form_keys_none');
    parts.push(t('form_version', { version: toLocalDigits(form.item.version || '1') }));
    if (form.missing > 0) parts.push(t('form_newer'));
    if (form.sealing.mode === 'e2ee') parts.push(t('form_e2ee'));
    return parts.join(' · ');
}
/** Where pressing a form leads: nowhere while nothing can be begun with it. */
function pageOf({ id, ready, item, sealing, sealingQuestion }: FormSummary): { to?: string } {
    if (ready === null || item.state !== 'open') return {};
    if (sealingQuestion === 'first') return { to: `/keys/${id}` };
    return sealingQuestion === 'none_left' && !sealing.keys.length ? {} : { to: `/fill/new/${id}` };
}

const looking = ref(false);
async function look() {
    looking.value = true;
    await engine.value?.sendNow();
    looking.value = false;
}
</script>

<template>
    <Screen :title="t('forms')" main="/">
        <Notices />
        <AsyncView v-slot="{ data }" :of="page">
            <div class="a-page">
                <section v-if="data.corrections.length" class="a-section">
                    <h2 class="ui-title-s">{{ t('to_correct') }}</h2>
                    <ul class="ui-list">
                        <ListRow
                            v-for="r in data.corrections"
                            :key="r.id"
                            :to="`/records/${r.id}`"
                            :icon="iconFlag"
                            :title="titleOf(r)"
                            :note="r.note || nameOf(r)"
                        />
                    </ul>
                </section>
                <section v-if="data.drafts.length" class="a-section">
                    <h2 class="ui-title-s">{{ t('go_on') }}</h2>
                    <ul class="ui-list">
                        <ListRow
                            v-for="r in data.drafts.slice(0, 3)"
                            :key="r.id"
                            :to="`/fill/draft/${r.id}`"
                            :icon="iconEditNote"
                            :title="titleOf(r)"
                            :note="
                                draftNote(
                                    r,
                                    t('draft_from', {
                                        form: nameOf(r),
                                        when: formatRelative(r.updatedAt, now),
                                    }),
                                )
                            "
                        />
                    </ul>
                    <Button v-if="data.drafts.length > 3" kind="text" to="/drafts">{{
                        t('all_drafts', { n: data.drafts.length })
                    }}</Button>
                </section>
                <SearchField v-if="data.forms.length > many" v-model="search" :label="t('forms_search')" />
                <section v-for="p in shown" :key="p.id" class="a-section">
                    <h2 class="ui-title-s">{{ p.name || t('forms') }}</h2>
                    <ul class="ui-list">
                        <ListRow
                            v-for="f in p.forms"
                            :key="f.id"
                            v-bind="pageOf(f)"
                            :icon="f.ready ? iconDescription : iconDownload"
                            :title="formName(f)"
                            :note="note(f)"
                        />
                    </ul>
                </section>
                <p v-if="search && shown.length === 0" class="ui-muted" role="status">
                    {{ t('forms_none_found') }}
                </p>
                <EmptyState
                    v-if="data.forms.length === 0 && !data.told"
                    :icon="iconDownload"
                    :heading="t('first_heading')"
                    :text="t('first_text')"
                >
                    <template #actions>
                        <Button :icon="iconSync" :busy="looking" @click="look">{{ t('look_now') }}</Button>
                    </template>
                </EmptyState>
                <EmptyState
                    v-else-if="data.forms.length === 0"
                    :icon="iconDescription"
                    :heading="t('forms_none')"
                    :text="t('forms_none_text', { name: person?.name ?? '' })"
                >
                    <template #actions>
                        <Button :icon="iconSync" :busy="looking" @click="look">{{ t('look_now') }}</Button>
                    </template>
                </EmptyState>
            </div>
        </AsyncView>
    </Screen>
</template>
