<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { RecordDetail } from '@/lib/api/types.gen';
import { formatDateTime, toLocalDigits } from '@/lib/i18n';
import CodeText from '@/ui/CodeText.vue';
import { type Data, say } from './answers';
import { sourceText } from './filters';
import { useForm } from './form';
import { d } from './words';

// Where a record comes from: who sent it with what, when, and what the app noted down by itself.
const props = defineProps<{ record: RecordDetail }>();
const { shape } = useForm();

const facts = computed(() => {
    const { record: r, made_with: device } = props.record;
    const all: [string, string][] = [
        [d('collected_by'), r.collector || d('nobody')],
        [d('source'), sourceText(r.source)],
        [d('link'), props.record.link_name],
        [d('link_person'), props.record.link_person],
        [d('device'), [device.model, device.os].filter(Boolean).join(' · ')],
        [d('app_version'), device.app],
        [d('version'), toLocalDigits(shape.version(r.version))],
        [d('finished'), r.completed_at ? formatDateTime(r.completed_at, 'short') : ''],
        [d('received'), formatDateTime(r.received_at, 'short')],
        [d('changed'), r.updated_at > r.received_at ? formatDateTime(r.updated_at, 'short') : ''],
    ];
    return all.filter(([, value]) => value);
});

/** When the form was opened and left, the number of the phone, and other things nobody typed in. */
const noted = computed(() => {
    const data = props.record.data as Data | null;
    if (!data) return [];
    return shape.fields
        .filter((f) => f.meta && f.kind === 'value' && !f.path.includes('/'))
        .map((f): [string, string] => [shape.label(f.path), say(shape, f, data[f.path]) ?? ''])
        .filter(([, value]) => value);
});
</script>

<template>
    <section class="ui-stack" aria-labelledby="d-facts">
        <h2 id="d-facts" class="ui-title-s">{{ d('facts') }}</h2>
        <dl class="d-facts">
            <div v-for="[name, value] in [...facts, ...noted]" :key="name">
                <dt>{{ name }}</dt>
                <dd>{{ value }}</dd>
            </div>
            <div>
                <dt>{{ d('record_id') }}</dt>
                <dd><CodeText :text="record.record.instance" :label="d('record_id')" /></dd>
            </div>
        </dl>
    </section>
</template>

<style>
.d-facts {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
}

.d-facts > div {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--kds-space-16);
}

.d-facts dt {
    flex: 0 0 8rem;
    color: var(--kds-color-on-surface-variant);
}

.d-facts dd {
    flex: 1 1 9rem;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}
</style>
