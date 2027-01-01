<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveDraft, LiveInteraction } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { kindName } from '@/polls/kinds';
import { letters } from '@/polls/value';
import { useAttempt, useSubmit } from '../../form';
import { keptBack, surveyOf } from './draft';
import { useSession } from './session';
import { h } from './words';

// Makes one survey of several polls that have not started yet. It takes the place of the first of them.
const props = defineProps<{ polls: readonly LiveInteraction[] }>();
const open = defineModel<boolean>('open', { required: true });
const session = useSession();
const title = ref('');
const chosen = ref<string[]>([]);
/** In the order of the session, whatever was ticked first. */
const these = computed(() => props.polls.filter((p) => chosen.value.includes(p.id)));

watch(open, (now) => {
    if (!now) return;
    title.value = '';
    chosen.value = [];
    form.clear();
});
const choose = (id: string, on: boolean) =>
    (chosen.value = on ? [...chosen.value, id] : chosen.value.filter((x) => x !== id));

/** Goes up when the dialog closes after a lost answer: the list behind it shows whether the survey is there. */
const closed = ref(0);
const attempt = useAttempt(() => closed.value, { open: () => open.value, read: () => closed.value++ });
/** The survey as it was sent, with the names of its questions, so that a second try asks for the same one. */
let made: { of: string; body: LiveDraft } | undefined;
function survey(polls: readonly LiveInteraction[]): LiveDraft {
    const of = JSON.stringify([title.value.trim(), polls]);
    if (made?.of !== of) made = { of, body: surveyOf(title.value.trim(), polls) };
    return made.body;
}

const form = useSubmit(
    ['title', 'polls'],
    async () => {
        const polls = these.value;
        const path = { session: session.id };
        const { id } = await call('POST /api/v1/live/{session}/interactions', {
            path,
            body: survey(polls),
            attempt,
        });
        // From here on nothing can get lost: at worst a poll is there twice.
        const order = session.room.interactions.map((i) => i.id).filter((i) => i !== id);
        order.splice(order.indexOf(polls[0]!.id), 0, id);
        const clean = await session.run(async () => {
            await call('PUT /api/v1/live/{session}/order', { path, body: { ids: order } });
            for (const p of polls)
                await call('DELETE /api/v1/live/{session}/interactions/{interaction}', {
                    path: { ...path, interaction: p.id },
                });
        });
        open.value = false;
        showSnack(h(clean ? 'gathered' : 'gathered_left'));
    },
    () => ({
        title: !title.value.trim()
            ? h('title_needed')
            : letters(title.value) > 300
              ? h('too_long', { n: 300 })
              : undefined,
        polls: chosen.value.length < 2 ? h('gather_two') : undefined,
    }),
    attempt,
);
</script>

<template>
    <Dialog v-model:open="open" :title="h('gather')">
        <form id="gather" class="ui-stack" novalidate @submit.prevent="form.submit">
            <p>{{ h('gather_text') }}</p>
            <TextField
                v-model="title"
                autocomplete="off"
                :label="h('gather_title')"
                :error="form.errors['title']"
            />
            <fieldset class="ui-stack-s">
                <legend class="ui-label">{{ h('gather_which') }}</legend>
                <Checkbox
                    v-for="(p, i) in polls"
                    :key="p.id"
                    :label="p.title"
                    :hint="kindName(p.kind)"
                    :error="i ? undefined : form.errors['polls']"
                    :model-value="chosen.includes(p.id)"
                    @update:model-value="choose(p.id, $event)"
                />
            </fieldset>
            <Banner v-if="keptBack(these)">{{ h('gather_hidden') }}</Banner>
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions>
            <Button kind="filled" type="submit" form="gather" :busy="form.busy">{{ h('gather_do') }}</Button>
        </template>
    </Dialog>
</template>
