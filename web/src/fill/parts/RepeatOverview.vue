<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue';
import type { Repeat, RepeatInstance } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconAdd,
    iconCheckCircle,
    iconDelete,
    iconEdit,
    iconError,
    iconHourglassEmpty,
    iconMoreVert,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useFill } from '../context';
import { entryName, entryState, entryTitle, elementOf } from '../tree';
import { t } from '../wording';
import { removeEntry } from './entries';
import { FormText } from './FormText';
import MediaBlock from './MediaBlock.vue';

// The entries of a repeat as cards, before its questions: to look through, add to, change and take out.
const props = defineProps<{ repeat: Repeat }>();
const emit = defineEmits<{ open: [entry: RepeatInstance]; add: [] }>();
const fill = useFill();
const name = computed(() => entryName(props.repeat));

/** What stands on a card is worked out only for cards that are drawn: a repeat can have hundreds of entries. */
const FIRST = 20;
const drawn = ref(FIRST);
const cards = computed(() =>
    props.repeat.instances
        .slice(0, drawn.value)
        .map((entry) => ({ entry, title: entryTitle(entry), state: entryState(entry) })),
);
const more = useTemplateRef<HTMLElement>('more');
let watcher: IntersectionObserver | undefined;
onMounted(() => {
    watcher = new IntersectionObserver((seen) => {
        if (seen.some((e) => e.isIntersecting)) drawn.value += FIRST;
    });
    watch(
        [more, drawn],
        () => {
            watcher?.disconnect();
            if (more.value) watcher?.observe(more.value);
        },
        { immediate: true, flush: 'post' },
    );
});
onBeforeUnmount(() => watcher?.disconnect());

const list = useTemplateRef<HTMLElement>('list');

async function act(what: string, entry: RepeatInstance) {
    if (what === 'change') return emit('open', entry);
    const at = entry.position - 1;
    if (!(await removeEntry(fill, entry))) return;
    await nextTick();
    // The card with the focus is gone; the next one, or the button that adds, takes it.
    const cards = list.value?.querySelectorAll<HTMLElement>('.fill-card-open') ?? [];
    (
        cards[Math.min(at, cards.length - 1)] ?? document.getElementById(`${elementOf(props.repeat)}-add`)
    )?.focus();
}
</script>

<template>
    <div class="fill-overview">
        <h2
            class="fill-label fill-overview-title fill-title"
            tabindex="-1"
            data-fill-focus
            v-bind="fill.speech.value"
            :dir="fill.dirOf(repeat)"
        >
            <FormText :text="repeat.label?.plain ? repeat.label : name" />
        </h2>
        <MediaBlock :media="repeat.media" :about="repeat.label?.plain ?? ''" />
        <p class="ui-muted">
            {{
                repeat.instances.length
                    ? t(repeat.canChange ? 'entries_how' : 'entries_fixed', { n: repeat.instances.length })
                    : t(repeat.canChange ? 'entries_none' : 'entries_none_fixed')
            }}
        </p>
        <p v-if="repeat.setAside" class="ui-muted" role="status">
            {{ t('entries_aside', { n: repeat.setAside }) }}
        </p>
        <ul ref="list" class="fill-cards">
            <li v-for="{ entry, title, state } in cards" :key="entry.id" class="fill-entry-card">
                <button type="button" class="fill-card-open ui-press" @click="emit('open', entry)">
                    <span class="fill-card-title">{{ title }}</span>
                    <span v-if="state.summary" class="ui-muted">{{ state.summary }}</span>
                    <StatusChip v-if="state.problems" tone="error" :icon="iconError">{{
                        t('entry_problems', { n: state.problems })
                    }}</StatusChip>
                    <StatusChip
                        v-else-if="state.missing || !state.answers"
                        tone="neutral"
                        :icon="iconHourglassEmpty"
                        >{{ t('entry_unfinished') }}</StatusChip
                    >
                    <StatusChip v-else tone="success" :icon="iconCheckCircle">{{
                        t('entry_complete', { n: state.answers })
                    }}</StatusChip>
                </button>
                <Menu
                    v-if="repeat.canChange"
                    :items="[
                        { id: 'change', label: t('entry_change'), icon: iconEdit },
                        { id: 'delete', label: t('entry_delete', { title }), icon: iconDelete, danger: true },
                    ]"
                    @choose="act($event, entry)"
                >
                    <template #trigger="{ props: trigger }">
                        <IconButton
                            v-bind="trigger"
                            :icon="iconMoreVert"
                            :label="t('entry_options', { title })"
                        />
                    </template>
                </Menu>
                <Icon v-else :icon="iconEdit" size="s" class="ui-muted" />
            </li>
        </ul>
        <div v-if="cards.length < repeat.instances.length" ref="more">
            <Button kind="text" @click="drawn += FIRST">{{ common('show_more') }}</Button>
        </div>
        <Button
            v-if="repeat.canChange"
            :id="`${elementOf(repeat)}-add`"
            kind="tonal"
            size="l"
            :icon="iconAdd"
            @click="emit('add')"
        >
            {{ t('entry_add', { label: name }) }}
        </Button>
    </div>
</template>

<style>
.fill-overview {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-16);
}

.fill-overview-title {
    font-size: var(--kds-type-headline-s-size);
}

.fill-cards {
    display: grid;
    gap: var(--kds-space-8);
}

.fill-cards:empty {
    display: none;
}

.fill-entry-card {
    display: flex;
    align-items: center;
    padding-inline-end: var(--kds-space-4);
    border: 1px solid var(--kds-color-outline);
    border-radius: var(--kds-radius-l);
}

[data-kds-scheme$='-hc'] .fill-entry-card {
    border-width: 2px;
}

.fill-card-open {
    display: grid;
    flex: 1;
    justify-items: start;
    gap: var(--kds-space-4);
    min-inline-size: 0;
    padding: var(--kds-space-12) var(--kds-space-16);
    border-radius: var(--kds-radius-l);
    overflow-wrap: anywhere;
}

.fill-card-title {
    font-size: var(--kds-type-body-l-size);
    font-weight: var(--kds-weight-strong);
}
</style>
