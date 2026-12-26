<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId } from 'vue';
import type { RecordOut } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Button from '@/ui/Button.vue';
import { useForm } from './form';
import RecordMarks from './RecordMarks.vue';
import { recordTitle } from './titles';
import { d } from './words';

// What one check has found: which records, and for each why it stands here.
defineProps<{
    heading: string;
    /** What was looked for and where the limit lies. */
    text: string;
    found: readonly { record: RecordOut; why?: string; key?: string }[];
    /** Why the check could not be made; then there is nothing found. */
    not?: string | undefined;
}>();
const form = useForm();
const id = useId();
const FIRST = 10;
const every = ref(false);
</script>

<template>
    <section class="d-check" :aria-labelledby="id">
        <h2 :id="id" class="ui-title-s">
            {{ heading }}
            <span v-if="!not" class="ui-num ui-muted d-check-n"
                >· {{ d('found_n', { n: found.length }) }}</span
            >
        </h2>
        <p class="ui-muted">{{ not ?? text }}</p>
        <ul v-if="found.length" class="d-check-found">
            <li v-for="f in every ? found : found.slice(0, FIRST)" :key="f.key ?? f.record.id">
                <Anchor :to="form.at([f.record.id])">{{ recordTitle(f.record) }}</Anchor>
                <strong v-if="f.why" class="ui-num">{{ f.why }}</strong>
                <span class="ui-caption ui-muted">
                    {{ f.record.collector || d('nobody') }} ·
                    {{ formatDateTime(f.record.received_at, 'short') }}
                </span>
                <RecordMarks :record="f.record" />
            </li>
        </ul>
        <Button v-if="found.length > FIRST && !every" kind="text" @click="every = true">
            {{ d('found_all', { n: found.length }) }}
        </Button>
    </section>
</template>

<style>
.d-check {
    padding-block: var(--kds-space-24);
    border-block-start: 1px solid var(--kds-color-divider);
}

.d-check-n {
    font-weight: var(--kds-weight-regular);
}

.d-check > p {
    max-inline-size: 44rem;
}

.d-check-found {
    margin-block-start: var(--kds-space-12);
}

.d-check-found > li {
    display: grid;
    grid-template-columns: minmax(12rem, 2fr) minmax(8rem, 1fr) minmax(12rem, 1.5fr) auto;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-16);
    padding-block: var(--kds-space-8);
    border-block-start: 1px solid var(--kds-color-divider);
}

@media (max-width: 47.99rem) {
    .d-check-found > li {
        grid-template-columns: repeat(auto-fit, minmax(min(9rem, 100%), 1fr));
    }
}
</style>
