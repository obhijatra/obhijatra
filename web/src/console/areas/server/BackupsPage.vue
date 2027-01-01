<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import { formatDate, toLocalDigits } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconBackup } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAttempt, useSubmit } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { t } from '../../words';
import BackupList from './BackupList.vue';
import { ended, pathOf, useBackups } from './backups';
import BackupState from './BackupState.vue';
import BackupTimes from './BackupTimes.vue';
import { s } from './words';

const backups = useBackups();
const x = computed(() => backups.data!);

const making = useSubmit(
    [],
    async (attempt) => {
        const before = x.value;
        await call('POST /api/v1/backups', { attempt });
        await backups.run();
        // With very little to copy it can be over by now, and without room it fails at once.
        // It has begun also when nothing new has come: the connection was lost, or the person is on another page by now.
        if (x.value.doing || x.value === before) showSnack(s('make_started'));
        else ended(before, x.value);
    },
    undefined,
    useAttempt(() => backups.data),
);
const complete = computed(() => x.value.items.filter((i) => !i.broken && !i.other && i.files));
/** A real file in the commands, so that they can be copied as they are. */
const file = computed(() => pathOf(x.value.folder, complete.value[0]?.name ?? 'obhijatra-….zip'));
</script>

<template>
    <PageHeader
        :title="s('backups')"
        :note="s('backups_about')"
        :above="[{ label: t('server'), to: '/server' }]"
    >
        <template v-if="backups.data?.lock" #actions>
            <Button
                kind="filled"
                :icon="iconBackup"
                :busy="making.busy || !!backups.data.doing"
                @click="making.submit()"
                >{{ s('make') }}</Button
            >
        </template>
    </PageHeader>
    <AsyncView :of="backups" :lines="8">
        <div class="ui-stack c-after-head">
            <Banner v-if="making.failure" tone="error">{{ making.failure }}</Banner>
            <BackupState :of="x" />
        </div>
        <div v-if="x.lock || x.items.length" class="c-sections">
            <PageSection :heading="s('kept')" :text="s('kept_text')">
                <BackupList :of="x" :complete="complete.length" @changed="backups.run()" />
            </PageSection>
            <template v-if="x.lock">
                <PageSection
                    :heading="s('when')"
                    :text="s('when_text', { time: toLocalDigits(x.clock.time) })"
                >
                    <BackupTimes :of="x" @saved="backups.set($event)" />
                </PageSection>
                <PageSection :heading="s('opens')" :text="s('opens_text')">
                    <div class="ui-stack-s">
                        <p class="ui-strong">
                            {{
                                s(x.lock.kind === 'key' ? 'opens_key' : 'opens_code', {
                                    when: formatDate(x.lock.since),
                                })
                            }}
                        </p>
                        <CodeText v-if="x.lock.fingerprint" :text="x.lock.fingerprint" :label="s('opens')" />
                        <p class="ui-muted">{{ s(x.may_lock ? 'opens_change_text' : 'opens_ask') }}</p>
                    </div>
                    <div v-if="x.may_lock">
                        <Button to="/server/backups/code">{{ s('opens_change') }}</Button>
                    </div>
                </PageSection>
                <PageSection :heading="s('back')" :text="s('back_text')">
                    <div class="ui-stack-s">
                        <p>{{ s('back_try') }}</p>
                        <CodeText
                            :text="`obhijatra restore --try &quot;${file}&quot;`"
                            :label="s('command')"
                        />
                    </div>
                    <div class="ui-stack-s">
                        <p>{{ s('back_do') }}</p>
                        <CodeText :text="`obhijatra restore &quot;${file}&quot;`" :label="s('command')" />
                    </div>
                    <div class="ui-stack-s">
                        <p>{{ s('back_replace') }}</p>
                        <CodeText
                            :text="`obhijatra restore --replace &quot;${file}&quot;`"
                            :label="s('command')"
                        />
                        <p class="ui-muted">{{ s('back_options') }}</p>
                    </div>
                </PageSection>
            </template>
        </div>
    </AsyncView>
</template>
