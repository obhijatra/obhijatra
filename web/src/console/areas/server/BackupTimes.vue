<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { BackupSettings, BackupsOut } from '@/lib/api/types.gen';
import { toLocalDigits } from '@/lib/i18n';
import { tag } from '@/lib/i18n/locale';
import Banner from '@/ui/Banner.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { t } from '../../words';
import { s } from './words';

// When backups are made by themselves, and how many of them stay.
const props = defineProps<{ of: BackupsOut }>();
const emit = defineEmits<{ saved: [now: BackupsOut] }>();

const draft = ref<BackupSettings>({ ...props.of.settings });
const EVERY = ['day', 'week', 'off'] as const;
const often = (every: string) => s(`every_${EVERY.find((e) => e === every) ?? 'day'}`);
const whole = useWhole<BackupSettings, BackupsOut>({
    parts: () => [
        { label: s('every'), of: (x) => often(x.every) },
        { label: s('weekday'), of: (x) => day(x.weekday) },
        { label: s('at'), of: (x) => toLocalDigits(x.at) },
        { label: s('keep'), of: (x) => s('keep_n', { n: x.keep }) },
    ],
    values: (x) => x.settings,
    read: () => draft.value,
    write: (x) => (draft.value = x),
    fetch: () => call('GET /api/v1/backups', {}),
    send: (values, { revision }) => call('PUT /api/v1/backups/settings', { body: { ...values, revision } }),
});
watch(
    () => props.of,
    (now) => whole.offer(now),
    { immediate: true },
);
useUnsaved(() => whole.dirty);

const form = useSubmit(['every', 'at', 'weekday', 'keep'], async () => {
    emit('saved', await whole.save());
    showSnack(t('saved'));
});

// 4 January 2026 was a Sunday.
const day = (n: number) =>
    new Intl.DateTimeFormat(tag(), { weekday: 'long', timeZone: 'UTC' }).format(Date.UTC(2026, 0, 4 + n));
const days = computed(() => [0, 1, 2, 3, 4, 5, 6].map((value) => ({ value, label: day(value) })));
/** The usual choices, and the one in force if it is another. */
const times = computed(() => {
    const full = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`);
    return [...new Set([...full, draft.value.at])]
        .sort()
        .map((value) => ({ value, label: toLocalDigits(value) }));
});
const amounts = computed(() =>
    [...new Set([2, 3, 5, 7, 14, 30, 60, 90, draft.value.keep])]
        .sort((a, b) => a - b)
        .map((value) => ({ value, label: s('keep_n', { n: value }) })),
);
</script>

<template>
    <form class="ui-stack" novalidate @submit.prevent="form.submit">
        <RadioGroup
            v-model="draft.every"
            :label="s('every')"
            :options="
                EVERY.map((value) => ({
                    value,
                    label: often(value),
                    hint: value === 'off' ? s('every_off_hint') : undefined,
                }))
            "
            :error="form.errors['every']"
        />
        <template v-if="draft.every !== 'off'">
            <Select
                v-if="draft.every === 'week'"
                v-model="draft.weekday"
                width="s"
                :label="s('weekday')"
                :options="days"
                :error="form.errors['weekday']"
            />
            <Select
                v-model="draft.at"
                width="s"
                :label="s('at')"
                :hint="s('at_hint')"
                :options="times"
                :error="form.errors['at']"
            />
            <Select
                v-model="draft.keep"
                width="s"
                :label="s('keep')"
                :hint="s('keep_hint')"
                :options="amounts"
                :error="form.errors['keep']"
            />
        </template>
        <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
        <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
        <div class="c-form-actions">
            <SaveChanges :dirty="whole.dirty" :busy="form.busy" />
        </div>
    </form>
</template>
