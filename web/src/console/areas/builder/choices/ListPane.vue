<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue';
import Button from '@/ui/Button.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconContentCopy, iconDelete, iconEdit, iconMoreVert } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { useEditor } from '../editor';
import { copyList, removeList, renameList, usersOf } from '../model/choices';
import { usePlaces } from '../place';
import { titleOf } from '../titles';
import { c } from '../words';
import ChoiceList from './ChoiceList.vue';
import ColumnName from './ColumnName.vue';
import ListName from './ListName.vue';
import { sayGone, shownLanguage, shownList } from './shown';

// One list of choices with everything that can be done with it, and the questions that use it.
const props = defineProps<{ list: string; table: boolean }>();
const emit = defineEmits<{ show: [list: string] }>();
const editor = useEditor();
const places = usePlaces();

const users = computed(() => usersOf(editor.book, props.list));
const FEW = 6;
const every = ref(false);
const questions = computed(() =>
    (every.value ? users.value : users.value.slice(0, FEW)).map((id) => ({
        id,
        title: titleOf(editor.book, editor.outline.byId.get(id), shownLanguage(editor)),
    })),
);

const choices = useTemplateRef<InstanceType<typeof ChoiceList>>('choices');
function reveal() {
    const { list, choice } = shownList.value ?? {};
    if (list === props.list && choice !== undefined) choices.value?.show(choice);
}
onMounted(reveal);
watch(shownList, reveal, { flush: 'post' });

const menu = computed((): MenuItem[] => [
    { id: 'rename', label: c('list_rename'), icon: iconEdit },
    { id: 'copy', label: c('list_copy'), icon: iconContentCopy },
    {
        id: 'remove',
        label: users.value.length ? c('list_remove_used', { n: users.value.length }) : c('list_remove'),
        icon: iconDelete,
        divider: true,
        danger: true,
        disabled: users.value.length > 0,
    },
]);
const naming = ref(false);
function act(id: string) {
    if (id === 'rename') naming.value = true;
    else if (id === 'copy') {
        let made = '';
        editor.change((book) => {
            const next = copyList(book, props.list);
            made = next.list;
            return next.book;
        });
        emit('show', made);
    } else {
        const name = props.list;
        editor.change((book) => removeList(book, name));
        sayGone(editor, c('list_removed', { name }));
    }
}
function rename(to: string) {
    editor.change((book) => renameList(book, props.list, to));
    emit('show', to);
}
const adding = ref(false);
</script>

<template>
    <section class="ui-stack list-pane" :aria-label="list">
        <div class="ui-stack-s">
            <div class="list-head">
                <h2 class="ui-title-s">{{ list }}</h2>
                <Menu :items="menu" @choose="act">
                    <template #trigger="{ props: button }">
                        <IconButton
                            v-bind="button"
                            :icon="iconMoreVert"
                            :label="c('list_more', { name: list })"
                        />
                    </template>
                </Menu>
            </div>
            <p v-if="!users.length" class="ui-muted">{{ c('list_unused') }}</p>
            <div v-else class="list-users">
                <span class="ui-muted">{{ c('list_used') }}</span>
                <ul class="list-questions">
                    <li v-for="x in questions" :key="x.id">
                        <button type="button" dir="auto" @click="places.open(x.id)">
                            {{ x.title }}
                        </button>
                    </li>
                </ul>
                <Button v-if="!every && users.length > FEW" kind="text" @click="every = true">{{
                    c('list_used_all', { n: users.length })
                }}</Button>
            </div>
        </div>
        <ChoiceList ref="choices" :list="list" :table="table">
            <template #tools>
                <Button v-if="table" kind="text" :icon="iconAdd" @click="adding = true">{{
                    c('column_add')
                }}</Button>
            </template>
        </ChoiceList>
        <ListName v-model:open="naming" :title="c('list_rename')" :now="list" @name="rename" />
        <ColumnName v-model:open="adding" @name="choices?.addColumn($event)" />
    </section>
</template>

<style>
.list-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
    overflow-wrap: anywhere;
}

.list-users {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--kds-space-4) var(--kds-space-12);
}

.list-questions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-4) var(--kds-space-16);
    min-inline-size: 0;
}

.list-questions button {
    color: var(--kds-color-link);
    text-align: start;
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 0.2em;
    overflow-wrap: anywhere;
}

@media (pointer: coarse) {
    .list-questions button {
        min-block-size: 44px;
    }
}
</style>
