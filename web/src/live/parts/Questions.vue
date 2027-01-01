<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import EmptyState from '@/ui/EmptyState.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import TextArea from '@/ui/TextArea.vue';
import { iconForum } from '@/ui/icons/icons';
import { useEntries } from '@/polls/entries';
import { similar } from '@/polls/similar';
import { letters } from '@/polls/value';
import { theirs, w } from '@/polls/words';
import { besides, itemsOf, toMistake, useDraft, useHere, useWriting } from '../here';
import { randomId } from '@/lib/uuid';
import EntryLine from './EntryLine.vue';

// The questions of the audience: asking one, and voting for those of others.
const props = defineProps<{ poll: LiveInteraction }>();
const { mine, ticket, over } = useHere();

const c = computed(() => props.poll.content);
const labels = computed(() => c.value.labels ?? []);
const label = (id: string | undefined) => labels.value.find((l) => l.id === id)?.name;
const limit = computed(() => c.value.length ?? 300);
const live = computed(() => props.poll.state === 'live' && !over.value);
const { value: draft, clear } = useDraft(ticket.session, props.poll.id, () => ({ text: '', label: '' }));
const wrong = ref<string>();
const form = useTemplateRef<HTMLElement>('form');
const named = ref(true);
const sort = ref('liked');
/** Only questions about this. */
const chosen = ref('');
const topic = computed(() => (label(chosen.value) === undefined ? '' : chosen.value));
watch(draft, () => (wrong.value = undefined), { deep: true });
useWriting(ticket, props.poll.id, () => draft.value.text);

const own = computed(() => mine.items(props.poll.id));
/** One's own that the list below does not have, although they are about the topic that is chosen. */
const apart = computed(() =>
    own.value.filter(
        (i) =>
            i.fate !== 'sent' ||
            i.state === 'waiting' ||
            i.state === 'dismissed' ||
            (!listed.value.has(i.id!) && (!topic.value || i.label === topic.value)),
    ),
);
const list = useEntries(itemsOf(ticket, props.poll.id), {
    changed: () => props.poll.totals?.changed ?? 0,
    filter: () => ({ sort: sort.value, group: topic.value }),
    every: 5_000,
});
const listed = computed(() => new Set(list.items.map((i) => i.id)));
const shown = computed(() =>
    list.items.filter((i) => !mine.isRemoved(i.id!) && !apart.value.some((o) => o.id === i.id)),
);
/** Questions of others that ask much the same as the one that is being written: a vote for one says more. */
const alike = computed(() =>
    similar(
        draft.value.text,
        list.items.filter((i) => i.state !== 'answered' && !own.value.some((o) => o.id === i.id)),
    ),
);

function ask() {
    const text = draft.value.text.trim();
    wrong.value = !text ? w('question_needed') : letters(text) > limit.value ? w('too_long') : undefined;
    if (wrong.value) return void toMistake(form.value);
    // Nobody should have to look for what they have just asked.
    if (topic.value !== draft.value.label) chosen.value = '';
    mine.do('item', {
        target: props.poll.id,
        value: {
            item: randomId(),
            text,
            named: named.value && !!mine.name,
            ...(draft.value.label && c.value.own_labels && { label: draft.value.label }),
        },
    });
    clear();
}
</script>

<template>
    <div class="ui-stack-l p-questions">
        <form v-if="live && c.asking" ref="form" class="p-ask" novalidate @submit.prevent="ask">
            <TextArea
                v-model="draft.text"
                :label="poll.title"
                :label-lang="theirs"
                :hint="c.moderated ? w('ask_moderated') : undefined"
                :limit="limit"
                :rows="2"
                :error="wrong"
            />
            <section v-if="alike.length" class="ui-stack-s" :aria-label="w('alike')">
                <p class="ui-label" role="status">{{ w('alike') }}</p>
                <ul class="p-entries">
                    <EntryLine
                        v-for="i in alike"
                        :key="i.id!"
                        :item="i"
                        :label="label(i.label)"
                        :limit="limit"
                        :votes="{ down: false, open: !!c.voting }"
                    />
                </ul>
            </section>
            <Select
                v-if="c.own_labels && labels.length"
                v-model="draft.label"
                :label="w('about')"
                :options="[
                    { value: '', label: w('about_none') },
                    ...labels.map((l) => ({ value: l.id, label: l.name })),
                ]"
            />
            <div class="p-ask-foot">
                <Chip v-if="mine.name" :pressed="!named" @click="named = !named">{{
                    w('ask_nameless')
                }}</Chip>
                <span v-else class="ui-caption ui-muted">{{ w('ask_none') }}</span>
                <Button kind="filled" type="submit">{{ w('ask') }}</Button>
            </div>
        </form>
        <div v-else>
            <h2 class="ui-title" dir="auto" :lang="theirs">{{ poll.title }}</h2>
            <p class="ui-muted">{{ w('ask_closed') }}</p>
        </div>

        <section v-if="apart.length" class="ui-stack-s">
            <h2 class="ui-title-s">{{ w('your_questions') }}</h2>
            <ul class="p-entries">
                <EntryLine
                    v-for="i in apart"
                    :key="i.id!"
                    :item="i"
                    :own="i"
                    :can-again="live && c.asking"
                    @again="draft.text = besides(draft.text, $event)"
                    :label="label(i.label)"
                    :limit="limit"
                />
            </ul>
        </section>

        <section class="ui-stack-s">
            <div class="p-list-head">
                <h2 class="ui-title-s">{{ w('questions_all') }}</h2>
                <Select
                    v-if="labels.length && (shown.length > 1 || topic)"
                    v-model="chosen"
                    hide-label
                    :label="w('topic')"
                    :options="[
                        { value: '', label: w('topic_all') },
                        ...labels.map((l) => ({ value: l.id, label: l.name })),
                    ]"
                />
                <SegmentedControl
                    v-if="shown.length > 1"
                    v-model="sort"
                    :label="w('order')"
                    :options="[
                        { value: 'liked', label: w('most_votes') },
                        { value: 'new', label: w('newest') },
                    ]"
                />
            </div>
            <ul v-if="shown.length" class="p-entries">
                <EntryLine
                    v-for="i in shown"
                    :key="i.id!"
                    :item="i"
                    :own="own.find((o) => o.id === i.id)"
                    :label="label(i.label)"
                    :limit="limit"
                    :votes="{ down: !!c.down, open: live && !!c.voting && i.state !== 'answered' }"
                    :can-reply="live && c.replies === 'all'"
                />
            </ul>
            <EmptyState
                v-else-if="list.round"
                :level="3"
                :icon="iconForum"
                :heading="w('questions_none')"
                :text="live && c.asking ? w('questions_first') : undefined"
            />
            <Button v-if="list.more" kind="outlined" :busy="list.loading" @click="list.next">{{
                w('more')
            }}</Button>
        </section>
    </div>
</template>
