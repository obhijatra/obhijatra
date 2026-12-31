<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconAdd, iconChevronRight } from '@/ui/icons/icons';
import { useEditor } from './editor';
import type { Item } from './model/outline';
import { infoOf } from './model/types';
import { usePlaces } from './place';
import MediaFields from './question/MediaFields.vue';
import { closeItem } from './question/repeats';
import WordingField from './question/WordingField.vue';
import { titleOf } from './titles';
import { q } from './words';

// A group or repeat: its heading, and what stands in it. Shown by QuestionPanel.
const props = defineProps<{ item: Item }>();
const editor = useEditor();
const places = usePlaces();
const repeats = computed(() => props.item.kind === 'repeat');

const PART = 30;
const shown = ref(PART);
const inside = computed(() =>
    props.item.children.slice(0, shown.value).map((child) => ({
        id: child.id,
        icon: infoOf(child).icon,
        title: titleOf(editor.book, child, editor.language),
    })),
);
const close = () => {
    const { id } = props.item;
    editor.change((book) => closeItem(book, id));
};
</script>

<template>
    <Banner v-if="!item.closed" tone="warning">
        {{ q(repeats ? 'repeat_open' : 'group_open') }}
        <template #actions>
            <Button kind="text" @click="close">{{ q('group_close') }}</Button>
        </template>
    </Banner>
    <div class="q-card">
        <WordingField
            as="question"
            column="label"
            :item="item"
            :label="q('wording_group')"
            :placeholder="q('wording_write_group')"
        />
        <MediaFields :item="item" />
        <div class="q-inside">
            <h3 class="ui-caption ui-muted">
                {{ q(repeats ? 'repeat_holds' : 'group_holds', { n: item.children.length }) }}
            </h3>
            <ul v-if="inside.length" class="q-children">
                <li v-for="child in inside" :key="child.id">
                    <button type="button" class="ui-press" @click="places.open(child.id)">
                        <Icon :icon="child.icon" />
                        <span dir="auto">{{ child.title }}</span>
                        <Icon :icon="iconChevronRight" size="s" />
                    </button>
                </li>
            </ul>
            <div class="ui-cluster">
                <Button v-if="item.children.length > shown" kind="text" @click="shown += 4 * PART">{{
                    common('show_more')
                }}</Button>
                <Button
                    kind="text"
                    class="q-flush"
                    :icon="iconAdd"
                    @click="places.add({ parent: item.id, before: null })"
                    >{{ q('group_add') }}</Button
                >
            </div>
        </div>
    </div>
</template>

<style>
.q-inside {
    display: grid;
    gap: var(--kds-space-4);
}

.q-children > li + li {
    border-block-start: 1px solid var(--kds-color-divider);
}

.q-children > li > button {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    inline-size: 100%;
    min-block-size: var(--ui-row);
    padding: var(--kds-space-4) var(--kds-space-8);
    border-radius: var(--kds-radius-s);
}

.q-children .ui-icon {
    color: var(--kds-color-on-surface-variant);
}

.q-children span {
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}
</style>
