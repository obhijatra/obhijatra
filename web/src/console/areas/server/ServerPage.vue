<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { ServerOut } from '@/lib/api/types.gen';
import { formatBytes, formatDate, formatDateTime, formatRelative, toLocalDigits } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import { can } from '../../session';
import { t } from '../../words';
import { useBackups } from './backups';
import BackupState from './BackupState.vue';
import { s } from './words';

// How the server is doing, for whoever looks after it. Backups come first: they are what cannot be
// made up for later.
const backups = can('backup.manage') ? useBackups() : undefined;
/** The time here when the server told its own. */
const here = ref(0);
const server = can('site.manage')
    ? useAsync(async (signal) => {
          const answer = await call('GET /api/v1/server', { signal });
          here.value = Date.now();
          return answer;
      })
    : undefined;
const x = computed(() => server!.data!);
// Without the internet nobody corrects the clock of a small computer.
const clocksDiffer = computed(() => Math.abs(x.value.clock.now - here.value) > 5 * 60_000);

const low = computed(() => x.value.free !== null && x.value.free < 2 * x.value.keep_free);
const failing = computed(() => x.value.chores.filter((c) => c.failed));
const tidied = computed(() => Math.max(0, ...x.value.chores.map((c) => c.at)));

type Key = Parameters<typeof s>[0];
function chore(id: string): string {
    const key = `chore_${id}` as Key;
    return s.has(key) ? s(key) : id;
}
function system(of: ServerOut): string {
    const key = `system_${of.system.replace('/', '_')}` as Key;
    return s.has(key) ? s(key) : of.system;
}
</script>

<template>
    <PageHeader :title="t('server')" :note="s('about')" />
    <PageSection v-if="backups" :heading="s('backups')" :text="s('backups_about')">
        <AsyncView v-slot="{ data }" :of="backups" :lines="4">
            <div class="ui-stack">
                <BackupState :of="data" />
                <div v-if="data.lock">
                    <Button to="/server/backups">{{ s('backups_open') }}</Button>
                </div>
            </div>
        </AsyncView>
    </PageSection>
    <AsyncView v-if="server" class="c-sections" :of="server" :lines="8">
        <PageSection :heading="s('room')" :text="s('room_text')">
            <Banner v-if="x.full || low" :tone="x.full ? 'error' : 'warning'">{{
                s(x.full ? 'free_full' : 'free_low')
            }}</Banner>
            <dl class="c-facts">
                <dt>{{ s('free') }}</dt>
                <dd>{{ x.free === null ? s('free_unknown') : formatBytes(x.free) }}</dd>
                <template v-if="x.keep_free">
                    <dt>{{ s('keep_free') }}</dt>
                    <dd>{{ formatBytes(x.keep_free) }}</dd>
                </template>
                <dt>{{ s('files') }}</dt>
                <dd>{{ s('files_n', { n: x.files, size: formatBytes(x.file_bytes) }) }}</dd>
                <dt>{{ s('database') }}</dt>
                <dd>
                    {{
                        s(x.database === 'postgres' ? 'database_postgres' : 'database_sqlite', {
                            size: formatBytes(x.database_bytes),
                        })
                    }}
                </dd>
            </dl>
        </PageSection>
        <PageSection :heading="s('work')" :text="s('work_text')">
            <Banner v-for="c in failing" :key="c.id" tone="warning">{{
                s('chore_failed', { job: chore(c.id) })
            }}</Banner>
            <dl class="c-facts">
                <dt>{{ s('arriving') }}</dt>
                <dd>
                    {{
                        s('arriving_n', {
                            n: x.arriving,
                            when: formatDate(x.arriving_since || x.started),
                        })
                    }}
                </dd>
                <template v-if="!failing.length">
                    <dt>{{ s('chores') }}</dt>
                    <dd>
                        {{ tidied ? s('chores_done', { when: formatRelative(tidied) }) : s('chores_soon') }}
                    </dd>
                </template>
            </dl>
        </PageSection>
        <PageSection :heading="s('connection')" :text="x.certificate ? s('connection_text') : undefined">
            <Banner v-if="x.certificate?.late" tone="error">{{
                s(x.certificate.renews ? 'certificate_late' : 'certificate_late_own', {
                    when: formatDate(x.certificate.until),
                })
            }}</Banner>
            <dl class="c-facts">
                <dt>{{ s('address') }}</dt>
                <dd v-if="x.address" lang="en" translate="no">{{ x.address }}</dd>
                <dd v-else>{{ s('address_none') }}</dd>
                <template v-if="x.certificate && !x.certificate.late">
                    <dt>{{ s('certificate') }}</dt>
                    <dd>
                        {{
                            s(x.certificate.renews ? 'certificate_renews' : 'certificate_own', {
                                when: formatDate(x.certificate.until),
                            })
                        }}
                    </dd>
                </template>
            </dl>
        </PageSection>
        <PageSection v-if="x.office" :heading="s('office')" :text="s('office_text')">
            <Banner v-if="x.office.elsewhere" tone="warning">{{
                s('office_elsewhere', { address: x.address })
            }}</Banner>
            <dl class="c-facts">
                <template v-if="x.office.page">
                    <dt>{{ s('office_page') }}</dt>
                    <dd lang="en" translate="no">{{ x.office.page }}</dd>
                </template>
                <dt>{{ s('office_name') }}</dt>
                <dd lang="en" translate="no">{{ x.office.name }}</dd>
                <dt>{{ s('office_until') }}</dt>
                <dd>{{ formatDate(x.office.until) }}</dd>
            </dl>
            <div v-if="x.office.page">
                <Button to="/server/notice">{{ s('notice') }}</Button>
            </div>
        </PageSection>
        <PageSection :heading="s('program')">
            <Banner v-if="clocksDiffer" tone="warning">{{
                s('clock_wrong', {
                    server: formatDateTime(x.clock.now),
                    device: formatDateTime(here),
                })
            }}</Banner>
            <dl class="c-facts">
                <dt>{{ s('version') }}</dt>
                <dd>{{ x.version }}</dd>
                <dt>{{ s('since') }}</dt>
                <dd>{{ formatDateTime(x.started) }}</dd>
                <dt>{{ s('system') }}</dt>
                <dd>{{ system(x) }}</dd>
                <dt>{{ s('clock') }}</dt>
                <dd>
                    {{
                        s('clock_text', {
                            time: toLocalDigits(x.clock.time),
                            zone: toLocalDigits(x.clock.zone),
                        })
                    }}
                </dd>
            </dl>
            <p>
                <Anchor to="/server/licences">{{ s('licences_open') }}</Anchor>
            </p>
        </PageSection>
    </AsyncView>
</template>
