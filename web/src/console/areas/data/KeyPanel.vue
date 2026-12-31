<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue';
import { common, errorText } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import Icon from '@/ui/Icon.vue';
import { iconKey, iconLock } from '@/ui/icons/icons';
import ProgressBar from '@/ui/ProgressBar.vue';
import type { KeyPair } from '../../keyfile';
import KeyInput from '../../parts/KeyInput.vue';
import { k } from '../../parts/keys';
import { useForm } from './form';
import { forget, opened } from './opened';
import type { OpenedForm } from './opened/form';
import { d } from './words';

// Above everything about an end-to-end encrypted form: says what can be seen without the key, takes
// the key file, and shows how far the opening is. The key never leaves this page.
const form = useForm();
const id = form.form.id;
const open = computed(() => opened.get(id));
const asking = ref(false);
async function ask() {
    await k.load();
    asking.value = true;
}

const at = shallowRef<OpenedForm | null>(null);
const wrong = shallowRef<unknown>(null);
const useless = ref(false);
/** Whether the key is one that the form seals to now; older records may still open with another. */
const fitting = (key: KeyPair) => form.form.encryption.recipients?.includes(key.recipient) ?? false;

async function take(key: KeyPair) {
    asking.value = false;
    wrong.value = null;
    useless.value = false;
    const { OpenedForm } = await import('./opened/form');
    const mine = (at.value = await OpenedForm.with(id, form.shape, key));
    try {
        await mine.look();
        if (at.value !== mine) return;
        // One that opens nothing is the wrong key, unless there is nothing yet and it fits the form.
        if (mine.state.of ? mine.state.otherKey === mine.state.of : !fitting(key)) {
            useless.value = true;
            mine.close();
        } else opened.set(id, mine);
    } catch (e) {
        if (at.value === mine) wrong.value = e;
        mine.close();
    }
    if (at.value === mine) at.value = null;
}
function stop() {
    at.value?.close();
    at.value = null;
}
onScopeDispose(stop);
</script>

<template>
    <ProgressBar
        v-if="at"
        class="d-key"
        :label="d('key_opening')"
        :value="at.state.of ? at.state.done : undefined"
        :max="at.state.of || undefined"
        :amount="at.state.of ? d('key_progress', { n: at.state.done, of: at.state.of }) : undefined"
    />
    <Button v-if="at" kind="text" class="c-flush d-key-stop" @click="stop">{{ common('cancel') }}</Button>
    <div v-else-if="open" class="d-key d-key-open">
        <p>
            <Icon :icon="iconKey" />
            <span>
                {{ d('key_open') }}
                <span class="ui-muted">{{ open.key.fingerprint }}</span>
            </span>
        </p>
        <Button kind="text" :icon="iconLock" @click="forget(id)">{{ d('key_close') }}</Button>
    </div>
    <Banner v-else :icon="iconLock" tone="info" :heading="d('key_heading')" class="d-key">
        {{ d('key_text') }}
        <template #actions>
            <Button kind="text" :icon="iconKey" @click="ask">{{ d('key_do') }}</Button>
        </template>
    </Banner>
    <Banner v-if="open && open.state.otherKey" tone="warning" class="d-key">
        {{ d('key_other', { n: open.state.otherKey }) }}
    </Banner>
    <Banner v-if="open && open.state.damaged" tone="warning" class="d-key">
        {{ d('key_damaged', { n: open.state.damaged }) }}
    </Banner>
    <Banner v-if="useless" tone="error" class="d-key">{{ d('key_useless') }}</Banner>
    <Banner v-if="wrong" tone="error" class="d-key">{{ errorText(wrong) }}</Banner>
    <Dialog v-if="asking" v-model:open="asking" :title="d('key_do')">
        <div class="ui-stack">
            <p>{{ d('key_dialog') }}</p>
            <KeyInput :label="d('key_file')" :hint="d('key_file_hint')" @key="take" />
        </div>
        <template #actions="{ close }">
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
        </template>
    </Dialog>
</template>

<style>
.d-key {
    margin-block-end: var(--kds-space-24);
}

.d-key-stop {
    margin-block: calc(-1 * var(--kds-space-16)) var(--kds-space-24);
}

.d-key-open {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-16);
}

.d-key-open > p {
    display: flex;
    gap: var(--kds-space-12);
}
</style>
