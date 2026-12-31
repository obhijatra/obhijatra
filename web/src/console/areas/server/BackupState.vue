<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { BackupsOut } from '@/lib/api/types.gen';
import { formatBytes, formatDateTime, formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import { can } from '../../session';
import { onServerClock, reason } from './backups';
import { s } from './words';

// How the backups stand: what is wrong with them, if anything is, and what the last good one holds.
const props = defineProps<{ of: BackupsOut }>();
const good = computed(() => props.of.good);
const doing = computed(() => {
    const d = props.of.doing;
    if (!d) return undefined;
    const known = d.doing === 'writing' || d.doing === 'checking' ? d.doing : 'waiting';
    // Only the writing of files can be measured; the database comes before them and is quick.
    const measured = known === 'writing' && d.done > 0 && d.total > 0;
    return {
        label: s(`doing_${known}`),
        value: measured ? d.done : undefined,
        max: d.total,
        amount: measured
            ? s('doing_amount', { done: formatBytes(d.done), total: formatBytes(d.total) })
            : undefined,
    };
});
/** The timetable goes by the clock of the server, which can be in another part of the world. */
const next = computed(() => {
    const { next: at, next_zone: zone } = props.of;
    if (!at) return s('next_never');
    const there = onServerClock(at, zone);
    return there === at ? formatDateTime(at) : s('next_server', { when: formatDateTime(there) });
});
</script>

<template>
    <div class="ui-stack">
        <Banner v-if="!of.lock" tone="warning" :heading="s('none')">
            {{ s(of.may_lock ? 'none_text' : 'none_ask') }}
            <template v-if="of.may_lock" #actions>
                <Button kind="text" to="/server/backups/code">{{ s('backups_set_up') }}</Button>
            </template>
        </Banner>
        <Banner v-else-if="of.failed && !of.doing" tone="error" :heading="s('failed')">{{
            reason(of.failed)
        }}</Banner>
        <Banner v-else-if="of.concern === 'old' && !of.doing" tone="warning" :heading="s('old')">{{
            s('old_text')
        }}</Banner>
        <Banner v-if="good?.missing" tone="error" :heading="s('missing')">{{
            s('missing_text', { n: good.missing })
        }}</Banner>
        <Banner v-if="good?.audit_broken" tone="error" :heading="s('audit_broken')">
            {{ s(can('audit.read') ? 'audit_broken_text' : 'audit_broken_ask') }}
            <template v-if="can('audit.read')" #actions>
                <Button kind="text" to="/audit">{{ s('audit_open') }}</Button>
            </template>
        </Banner>
        <ProgressBar v-if="doing" v-bind="doing" :note="s('doing_note')" />
        <dl v-if="of.lock" class="c-facts">
            <dt>{{ s('good') }}</dt>
            <dd>
                <template v-if="good">{{ formatDateTime(good.at) }} ({{ formatRelative(good.at) }})</template>
                <template v-else>{{ s('good_never') }}</template>
            </dd>
            <template v-if="good">
                <dt>{{ s('holds') }}</dt>
                <dd>
                    {{
                        s('holds_text', {
                            records: good.records,
                            files: good.files,
                            size: formatBytes(good.bytes),
                        })
                    }}
                </dd>
                <dt>{{ s('tested') }}</dt>
                <dd>{{ s(good.tried ? 'tested_back' : 'tested_read') }}</dd>
            </template>
            <dt>{{ s('next') }}</dt>
            <dd>{{ next }}</dd>
        </dl>
    </div>
</template>
