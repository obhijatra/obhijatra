<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import { Attempt } from '@/lib/api/attempt';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import { wholeMove } from '@/polls/course';
import { useSubmit } from '../../form';
import { useSession } from './session';
import { h } from './words';

// A message that stands above everything on the screen in the room and on all phones.
const open = defineModel<boolean>('open', { required: true });
const session = useSession();
const text = ref('');
const minutes = ref(0);
const there = ref('');

watch(open, (now) => {
    if (!now) return;
    there.value = session.room.notice?.text ?? '';
    text.value = there.value;
    form.clear();
});

async function put(words: string) {
    await call('POST /api/v1/live/{session}/control', {
        path: { session: session.id },
        body: wholeMove({ do: 'notice', text: words, minutes: words ? minutes.value : 0 }),
        attempt: new Attempt(),
    });
    await session.run(async () => {});
    open.value = false;
    showSnack(h(words ? 'notice_shown' : 'notice_gone'));
}
const form = useSubmit(
    ['text'],
    () => put(text.value.trim()),
    () => ({ text: text.value.trim() ? undefined : h('notice_needed') }),
);
const taking = useSubmit([], () => put(''));
</script>

<template>
    <Dialog v-model:open="open" :title="h('notice')">
        <form id="notice" class="ui-stack" novalidate @submit.prevent="form.submit">
            <TextArea
                v-model="text"
                :rows="3"
                :limit="300"
                :label="h('notice_text')"
                :hint="h('notice_hint')"
                :error="form.errors['text']"
            />
            <Select
                v-model="minutes"
                :label="h('notice_long')"
                :options="
                    [0, 1, 5, 10, 30].map((n) => ({
                        value: n,
                        label: n ? h('minutes_n', { n }) : h('notice_until'),
                    }))
                "
            />
            <Banner v-if="form.failure ?? taking.failure" tone="error">{{
                form.failure ?? taking.failure
            }}</Banner>
        </form>
        <template #actions>
            <Button v-if="there" kind="text" :busy="taking.busy" @click="taking.submit()">{{
                h('notice_take')
            }}</Button>
            <Button kind="filled" type="submit" form="notice" :busy="form.busy">{{
                h('notice_show')
            }}</Button>
        </template>
    </Dialog>
</template>
