<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import { Attempt } from '@/lib/api/attempt';
import { errorText } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconOpenInNew } from '@/ui/icons/icons';
import Skeleton from '@/ui/Skeleton.vue';
import { person } from '../../session';
import { useSession } from './session';
import { h } from './words';

// Makes the link for the screen in the room: for this computer, or for another one at the projector.
const open = defineModel<boolean>('open', { required: true });
const session = useSession();
const link = ref('');
const failed = ref('');

async function make() {
    failed.value = '';
    try {
        const { id } = await call('POST /api/v1/live/{session}/screen', {
            path: { session: session.id },
            attempt: new Attempt(),
        });
        link.value = `${person().site.url}/live/screen/#${id}`;
    } catch (e) {
        failed.value = errorText(e);
    }
}
watch(open, (now) => {
    if (now && !link.value) void make();
});
/** On this computer the page stays at the address where the person is signed in. */
const here = () => link.value.replace(person().site.url, location.origin);
</script>

<template>
    <Dialog v-model:open="open" :title="h('screen')">
        <div class="ui-stack">
            <p>{{ h('screen_text') }}</p>
            <p v-if="session.may" class="ui-muted">{{ h('screen_keys') }}</p>
            <Banner v-if="failed" tone="error">
                {{ failed }}
                <template #actions
                    ><Button kind="text" @click="make">{{ h('look_again') }}</Button></template
                >
            </Banner>
            <Skeleton v-else-if="!link" :lines="2" />
            <div v-else>
                <p class="ui-label">{{ h('screen_elsewhere') }}</p>
                <CodeText :text="link" :label="h('screen_link')" />
                <p class="ui-caption ui-muted">{{ h('screen_secret') }}</p>
            </div>
        </div>
        <template #actions>
            <Button
                kind="filled"
                :icon="iconOpenInNew"
                :disabled="!link"
                :href="link ? here() : undefined"
                target="_blank"
                rel="noopener"
                @click="open = false"
                >{{ h('screen_here') }}</Button
            >
        </template>
    </Dialog>
</template>
