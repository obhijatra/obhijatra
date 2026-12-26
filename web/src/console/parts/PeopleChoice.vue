<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Person } from '@/lib/api/types.gen';
import Checkbox from '@/ui/Checkbox.vue';
import SearchField from '@/ui/SearchField.vue';
import { t } from '../words';

// Boxes to choose several people from a team, with a search once there are many.
const props = defineProps<{ people: readonly Person[]; label: string; hint?: (x: Person) => string }>();
const chosen = defineModel<Set<string>>({ required: true });

const search = ref('');
const found = computed(() => {
    const words = search.value.trim().toLocaleLowerCase();
    return props.people.filter((x) => `${x.name} ${x.email}`.toLocaleLowerCase().includes(words));
});
function choose(id: string, yes: boolean) {
    const next = new Set(chosen.value);
    if (yes) next.add(id);
    else next.delete(id);
    chosen.value = next;
}
</script>

<template>
    <SearchField v-if="people.length > 8" v-model="search" :label="t('people_find')" />
    <slot />
    <fieldset class="c-who">
        <legend class="ui-visually-hidden">{{ label }}</legend>
        <Checkbox
            v-for="x in found"
            :key="x.id"
            :model-value="chosen.has(x.id)"
            :label="x.name"
            :hint="hint?.(x)"
            @update:model-value="(yes) => choose(x.id, !!yes)"
        />
        <p v-if="!found.length" class="ui-muted">{{ t('nothing_found') }}</p>
    </fieldset>
</template>

<style>
.c-who {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
    gap: var(--kds-space-4) var(--kds-space-24);
    max-block-size: 24rem;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    border: 0;
}
</style>
