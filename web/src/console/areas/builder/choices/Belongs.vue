<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconClose, iconFilterList } from '@/ui/icons/icons';
import { useEditor } from '../editor';
import { earlierChoices, filterOf, readTies, tie, untie, without } from '../model/cascade';
import { sourceOf } from '../model/source';
import RuleField from '../RuleField.vue';
import { titleOf } from '../titles';
import { c } from '../words';
import AskQuestion from './AskQuestion.vue';
import { shownLanguage } from './shown';

// Shows only the choices that belong to an earlier answer: villages of the chosen district. That much is chosen
// from a list here; every other filter is a rule like any other.
const props = defineProps<{ id: number }>();
const editor = useEditor();
const item = computed(() => editor.outline.byId.get(props.id)!);
const language = computed(() => shownLanguage(editor));

const filter = computed(() => filterOf(editor.book, item.value));
const own = computed(() => sourceOf(item.value) === 'list');
const ties = computed(() => (own.value ? readTies(filter.value) : null));
const earlier = computed(() => (own.value ? earlierChoices(editor.book, item.value) : []));
const free = computed(() => earlier.value.filter((x) => !ties.value?.some((y) => y.question === x.name)));

/** Shows the filter as a rule, because it is one that this cannot show or somebody asked for it. */
const asRule = ref(false);
watch(
    () => props.id,
    () => (asRule.value = false),
);
const rule = computed(() => asRule.value || (!!filter.value && !ties.value?.length));

const lines = computed(() =>
    (ties.value ?? []).map((x) => {
        const question = editor.outline.byName.get(x.question)?.[0];
        return {
            ...x,
            title: question ? titleOf(editor.book, question, language.value) : x.question,
            missing: without(editor.book, item.value.list, x.key),
        };
    }),
);

const add = (id: number) => editor.change((book) => tie(book, props.id, editor.outline.byId.get(id)!));
const drop = (question: string) => editor.change((book) => untie(book, props.id, question));
</script>

<template>
    <div class="ui-stack-s">
        <template v-if="rule">
            <h3 class="ui-label">{{ c('filter') }}</h3>
            <RuleField :id="id" column="choice_filter" :label="c('filter')" />
        </template>
        <template v-else-if="lines.length">
            <h3 class="ui-label">{{ c('belongs') }}</h3>
            <ul class="ui-stack-s belongs-lines">
                <li v-for="x in lines" :key="x.question" class="ui-stack-s">
                    <div class="belongs-line">
                        <span>{{ c('belongs_line', { question: x.title }) }}</span>
                        <IconButton
                            small
                            :icon="iconClose"
                            :label="c('belongs_remove', { question: x.title })"
                            @click="drop(x.question)"
                        />
                    </div>
                    <Banner v-if="x.missing" tone="warning">{{
                        c('belongs_missing', { n: x.missing, question: x.title })
                    }}</Banner>
                </li>
            </ul>
        </template>
        <div v-if="!rule" class="choice-tools">
            <AskQuestion
                v-if="free.length"
                :key="id"
                :add="c(lines.length ? 'belongs_add_more' : 'belongs_add')"
                :icon="iconFilterList"
                :label="c('belongs_question')"
                :options="free.map((x) => ({ value: x.id, label: titleOf(editor.book, x, language) }))"
                @chosen="add"
            />
            <Button kind="text" :icon="own ? undefined : iconFilterList" @click="asRule = true">{{
                c('filter_as_rule')
            }}</Button>
        </div>
    </div>
</template>

<style>
.belongs-lines {
    padding: 0;
    list-style: none;
}

.belongs-line {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
}
</style>
