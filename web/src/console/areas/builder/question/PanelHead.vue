<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore, iconLanguage } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import { useEditor } from '../editor';
import type { Item } from '../model/outline';
import type { TypeInfo } from '../model/types';
import { typeName } from '../typeWords';
import { q } from '../words';
import { useLanguages } from './opened';

// Above the question: what kind it is, and in which language its wording is shown.
const props = defineProps<{ item: Item; info: TypeInfo }>();
const editor = useEditor();
const { all, languages, current } = useLanguages();

const named = (language: { title: string }) => language.title || q('language_none');
const ALL = 'all';
const items = computed(() => [
    ...languages.value.map((language, i) => ({
        id: String(i),
        label: named(language),
        checked: !all.value && language.name === current.value,
    })),
    { id: ALL, label: q('languages_all'), checked: all.value, divider: true },
]);
const menu = useTemplateRef<{ close(): void }>('menu');
function choose(id: string) {
    menu.value?.close();
    all.value = id === ALL;
    if (id !== ALL) editor.language = languages.value[Number(id)]!.name;
}
const now = computed(() =>
    all.value
        ? q('languages_all')
        : named(languages.value.find((language) => language.name === current.value) ?? languages.value[0]!),
);
const kind = computed(() => (props.item.kind === 'stray' ? props.item.type : typeName(props.info.type)));
</script>

<template>
    <div class="q-head">
        <h2 class="ui-label"><Icon :icon="info.icon" size="s" /> {{ kind }}</h2>
        <Menu v-if="languages.length > 1" ref="menu" :items="items" :label="q('languages')" @choose="choose">
            <template #trigger="{ props: trigger }">
                <Button v-bind="trigger" kind="text" :icon="iconLanguage" :trailing="iconExpandMore">
                    <span class="ui-visually-hidden">{{ q('languages') }}: </span>{{ now }}
                </Button>
            </template>
        </Menu>
    </div>
</template>

<style>
.q-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-4) var(--kds-space-16);
    min-block-size: var(--ui-control);
}

.q-head > h2 {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
    color: var(--kds-color-on-surface-variant);
}
</style>
