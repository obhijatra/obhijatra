<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import type { ListRow, ListRowStep } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { useSubmit } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import ChooseValues from './ChooseValues.vue';
import { clashesOf } from './draft';
import { l } from './words';

// Two changes met in this row, and a person says which values are right.
const props = defineProps<{
    row: ListRow;
    steps: readonly ListRowStep[];
    save: (chosen: Record<string, string>, attempt: Attempt) => Promise<unknown>;
}>();
const clashes = computed(() => clashesOf(props.row, props.steps));
const chosen = ref<Record<string, string>>({});
const form = useSubmit([], (attempt) => props.save(chosen.value, attempt));
</script>

<template>
    <PageSection :heading="l('clash_title')" :text="l('clash_text')">
        <form class="c-form" novalidate @submit.prevent="form.submit">
            <ChooseValues v-model="chosen" :clashes="clashes" />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <Button kind="filled" type="submit" :busy="form.busy">{{ l('clash_do') }}</Button>
            </div>
        </form>
    </PageSection>
</template>
