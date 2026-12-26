<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { ReceiverOut } from '@/lib/api/types.gen';
import { formatDateTime, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import { confirm } from '@/ui/dialogs';
import { iconCheck, iconSchedule, iconWarning } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import PageHeader from '@/ui/PageHeader.vue';
import SearchField from '@/ui/SearchField.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { useQuery } from '../../query';
import { useTitle } from '../../title';
import { t } from '../../words';
import { forWhom, titleOf } from './message';
import { m } from './words';

// One message, who has received it, and who cannot.
const { project, can, at, above } = useProject();
const router = useRouter();
const { ask, show } = useQuery();
const path = { project: project.id, message: useRoute().params['message'] as string };
const detail = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/messages/{message}', { path, signal }),
);
const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const title = computed(() => (detail.data ? titleOf(detail.data.message) : m('message')));
useTitle(() => title.value);

const search = ref('');
const waiting = computed(() => ask('waiting') === 'true');
/** People it is for whom this person, who looks after others, does not see. */
const hidden = computed(() => {
    const { message, receivers: seen } = detail.data!;
    return Math.max(0, message.people - seen.length);
});
/** Who lacks it stands first. */
const receivers = computed(() => {
    const words = search.value.trim().toLocaleLowerCase();
    return (detail.data?.receivers ?? [])
        .filter((x) => x.name.toLocaleLowerCase().includes(words) && !(waiting.value && x.received_at))
        .sort((a, b) => Number(!!a.received_at) - Number(!!b.received_at));
});
const stateOf = (x: ReceiverOut) =>
    x.received_at
        ? { icon: iconCheck, note: m('state_received', { when: formatRelative(x.received_at) }) }
        : x.devices
          ? { icon: iconSchedule, note: m('state_waiting') }
          : { icon: iconWarning, note: m('no_device') };

async function takeBack() {
    const yes = await confirm({
        title: m('take_back_title', { title: title.value }),
        text: m('take_back_what', { n: detail.data!.message.received }),
        confirm: m('take_back'),
        danger: true,
        work: () => call('DELETE /api/v1/projects/{project}/messages/{message}', { path }),
    });
    if (!yes) return;
    showSnack(m('is_taken_back'));
    await router.replace(at('messages'));
}
</script>

<template>
    <AsyncView v-slot="{ data }" :of="detail">
        <PageHeader
            :title="title"
            :note="m('sent_by', { when: formatDateTime(data.message.at), name: data.message.from_name })"
            :above="above('messages')"
        />
        <PageSection :heading="m('message')" :text="forWhom(data.message, roles.data?.roles ?? [])">
            <p class="c-message ui-prose">{{ data.message.body }}</p>
        </PageSection>
        <PageSection :heading="m('receivers')" :text="m('receivers_text')">
            <p>{{ m('received_by', { n: data.message.received, all: data.message.people }) }}</p>
            <p v-if="hidden">{{ m('receivers_hidden', { n: hidden }) }}</p>
            <SearchField v-if="data.receivers.length > 8" v-model="search" :label="m('person_find')" />
            <div v-if="data.message.received">
                <Chip :pressed="waiting" @click="show({ waiting: waiting ? '' : 'true' })">
                    {{ m('only_waiting') }}
                </Chip>
            </div>
            <ul class="ui-list">
                <ListRow
                    v-for="x in receivers"
                    :key="x.id"
                    :title="x.name"
                    :icon="stateOf(x).icon"
                    :note="stateOf(x).note"
                >
                    <template v-if="!x.received_at && !x.devices && can('devices.manage')" #end>
                        <Button kind="text" :to="`${at('devices', 'connect')}?person=${x.id}`">
                            {{ m('connect') }}
                        </Button>
                    </template>
                </ListRow>
            </ul>
            <p v-if="!receivers.length" class="ui-muted">{{ t('nothing_found') }}</p>
        </PageSection>
        <PageSection v-if="!hidden" :heading="m('take_back')" :text="m('take_back_text')">
            <div>
                <Button kind="danger-text" class="c-flush" @click="takeBack">{{ m('take_back') }}</Button>
            </div>
        </PageSection>
    </AsyncView>
</template>

<style>
.c-message {
    overflow-wrap: anywhere;
    white-space: pre-line;
}
</style>
