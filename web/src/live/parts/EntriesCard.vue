<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import TextArea from '@/ui/TextArea.vue';
import { useEntries } from '@/polls/entries';
import { isOpen } from '@/polls/room';
import { letters, likeAList } from '@/polls/value';
import { w } from '@/polls/words';
import { besides, itemsOf, toMistake, useDraft, useHere, useWriting } from '../here';
import { randomId } from '@/lib/uuid';
import type { MyItem } from '../mine';
import EntryLine from './EntryLine.vue';
import PollFrame from './PollFrame.vue';

// Answers in free text and ideas: writing one or several, and reading what the others wrote.
const props = defineProps<{ poll: LiveInteraction }>();
const { mine, ticket, over, least } = useHere();

const c = computed(() => props.poll.content);
const limit = computed(() => c.value.length ?? 300);
const own = computed(() => mine.items(props.poll.id));
const left = computed(() => Math.max(0, (c.value.entries ?? 1) - own.value.length));
const open = computed(() => isOpen(props.poll) && !over.value);
/** What the others wrote is there for whoever has written something, and when writing is over. */
const readable = computed(
    () => props.poll.results === 'shown' && !props.poll.totals?.few && (!open.value || own.value.length > 0),
);
const { value: draft, clear } = useDraft(ticket.session, props.poll.id, () => '');
const wrong = ref<string>();
const form = useTemplateRef<HTMLElement>('form');
const sort = ref(c.value.sort === 'liked' ? 'liked' : 'new');
watch(draft, () => (wrong.value = undefined));
useWriting(ticket, props.poll.id, () => draft.value);

const list = useEntries(
    (query, signal) =>
        readable.value
            ? itemsOf(ticket, props.poll.id)(query, signal)
            : Promise.resolve(new Response('{"changed":0,"items":[]}')),
    {
        changed: () => (readable.value ? (props.poll.totals?.changed ?? 0) + 1 : 0),
        filter: () => ({ sort: sort.value }),
        every: 5_000,
    },
);
const others = computed(() =>
    list.items.filter((i) => !mine.isRemoved(i.id!) && !own.value.some((o) => o.id === i.id)),
);
/** One's own as the others see it, with what they think of it. */
const seen = (i: MyItem) => list.items.find((x) => x.id === i.id) ?? i;
const group = (id: string | undefined) => c.value.groups?.find((g) => g.id === id)?.name;

function add() {
    const text = draft.value.trim();
    wrong.value = !text ? w('text_needed') : letters(text) > limit.value ? w('too_long') : undefined;
    if (wrong.value) return void toMistake(form.value);
    mine.do('item', {
        target: props.poll.id,
        value: { item: randomId(), text, named: !!c.value.show_names && !!mine.name },
    });
    clear();
}
</script>

<template>
    <PollFrame :poll="poll">
        <form v-if="open && left > 0" ref="form" class="p-form" novalidate @submit.prevent="add">
            <TextArea
                v-model="draft"
                :label="poll.kind === 'ideas' ? w('your_idea') : w('your_text')"
                :hint="
                    [
                        poll.kind === 'ideas' && (c.entries ?? 1) > 1 && w('one_idea'),
                        (c.entries ?? 1) > 1 && w('entries_left', { n: left }),
                        c.moderated && w('text_moderated'),
                    ]
                        .filter(Boolean)
                        .join(' ') || undefined
                "
                :limit="limit"
                :error="wrong"
            />
            <p v-if="poll.kind === 'ideas' && left > 1 && likeAList(draft)" role="status">
                {{ w('many_ideas') }}
            </p>
            <p v-if="c.show_names" class="ui-caption ui-muted">
                {{ mine.name ? w('shows_name', { name: mine.name }) : w('shows_none') }}
            </p>
            <Button kind="filled" size="l" block type="submit">{{ w('send') }}</Button>
        </form>
        <p v-else-if="open" class="ui-muted">{{ w('entries_all') }}</p>
        <p v-else class="ui-muted">{{ w('closed_list') }}</p>

        <section v-if="own.length" class="ui-stack-s">
            <h3>{{ w('yours_n', { n: own.length }) }}</h3>
            <ul class="p-entries">
                <EntryLine
                    v-for="i in own"
                    :key="i.id!"
                    :item="seen(i)"
                    :own="i"
                    :can-again="open"
                    @again="draft = besides(draft, $event)"
                    :label="group(i.group)"
                    :limit="limit"
                    :reactions="c.reactions ? { open: false } : undefined"
                />
            </ul>
        </section>
        <p v-if="poll.results === 'shown' && poll.totals?.few" class="ui-muted">
            {{ open ? w('few', { n: least }) : w('few_closed') }}
        </p>
        <section v-if="readable && others.length" class="ui-stack-s">
            <div class="p-list-head">
                <h3>{{ w('others') }}</h3>
                <SegmentedControl
                    v-if="c.reactions && others.length > 2"
                    v-model="sort"
                    :label="w('order')"
                    :options="[
                        { value: 'new', label: w('newest') },
                        { value: 'liked', label: w('liked') },
                    ]"
                />
            </div>
            <ul class="p-entries">
                <EntryLine
                    v-for="i in others"
                    :key="i.id!"
                    :item="i"
                    :label="group(i.group)"
                    :limit="limit"
                    :reactions="c.reactions ? { open } : undefined"
                />
            </ul>
            <Button v-if="list.more" kind="outlined" :busy="list.loading" @click="list.next">{{
                w('more')
            }}</Button>
        </section>
    </PollFrame>
</template>
