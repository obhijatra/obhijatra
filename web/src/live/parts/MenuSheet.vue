<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import TextField from '@/ui/TextField.vue';
import { confirm } from '@/ui/dialogs';
import { iconOpenInNew } from '@/ui/icons/icons';
import { spacedCode } from '@/polls/room';
import { letters } from '@/polls/value';
import { theirs, w } from '@/polls/words';
import { toMistake, useHere } from '../here';
import { leave } from '../state';
import FateLine from './FateLine.vue';
import Kept from './Kept.vue';

// Everything that is not a question: one's name, links of the hosts, the look of the page, leaving.
const open = defineModel<boolean>('open', { required: true });
const { mine, follower, over } = useHere();
const session = computed(() => follower.room.session!);
const name = ref(mine.name);
const wrong = ref<string>();
const form = useTemplateRef<HTMLElement>('form');
const trouble = computed(() => mine.trouble('name'));
/** The name in the field was sent just now. */
const saved = ref(false);
const fate = computed(() =>
    mine.isWaiting('name') ? 'sending' : (trouble.value?.fate ?? (saved.value ? 'sent' : undefined)),
);
watch(open, (now) => {
    if (!now) return;
    name.value = mine.name;
    wrong.value = undefined;
    saved.value = false;
});
watch(name, () => (saved.value = false));

function save() {
    const n = name.value.trim().replace(/\s+/g, ' ');
    wrong.value =
        !n && session.value.names === 'needed'
            ? w('name_needed')
            : letters(n) > 60
              ? w('name_long')
              : undefined;
    if (wrong.value) return void toMistake(form.value);
    if (n !== mine.name) mine.do('name', { value: { name: n } });
    saved.value = true;
}

async function go() {
    const yes = await confirm({
        title: w('leave_sure'),
        text: mine.waiting.length ? w('leave_waiting') : w('leave_text'),
        confirm: w('leave'),
        danger: true,
    });
    if (yes) leave();
}
</script>

<template>
    <BottomSheet v-model:open="open" :title="w('menu')">
        <div class="ui-stack-l">
            <p>
                <strong dir="auto">{{ session.name }}</strong><br />
                <span class="ui-muted">{{ w('code_is', { code: spacedCode(session.code) }) }}</span>
            </p>
            <form
                v-if="session.names !== 'off' && !over"
                ref="form"
                class="p-form"
                novalidate
                @submit.prevent="save"
            >
                <TextField
                    v-model="name"
                    :label="w('your_name')"
                    :hint="session.names === 'needed' ? undefined : w('name_hint')"
                    :error="wrong"
                    autocomplete="name"
                />
                <div class="ui-cluster">
                    <Button type="submit">{{ w('name_save') }}</Button>
                    <FateLine :fate="fate" :code="trouble?.code" />
                </div>
            </form>
            <section v-if="session.links.length" class="ui-stack-s">
                <h3>{{ w('links') }}</h3>
                <ul class="p-links">
                    <li v-for="(l, i) in session.links" :key="i">
                        <a :href="l.url" target="_blank" rel="noopener noreferrer"
                            ><bdi :lang="theirs">{{ l.text }}</bdi
                            ><Icon :icon="iconOpenInNew" size="s" :label="w('new_tab')"
                        /></a>
                    </li>
                </ul>
            </section>
            <AppearanceSettings />
            <section class="ui-stack-s">
                <h3>{{ w('kept_title') }}</h3>
                <Kept :names="session.names" :days="session.keep_days" :name="mine.name" />
            </section>
            <Button kind="danger-text" @click="go">{{ w('leave') }}</Button>
        </div>
    </BottomSheet>
</template>
