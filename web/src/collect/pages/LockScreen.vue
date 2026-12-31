<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onScopeDispose, ref, useTemplateRef, watch } from 'vue';
import { type Person, isCode } from '@/device';
import { common, errorText, toLocalDigits } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import Avatar from '@/ui/Avatar.vue';
import Banner from '@/ui/Banner.vue';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconGroupAdd, iconTranslate } from '@/ui/icons/icons';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import ListRow from '@/ui/ListRow.vue';
import StatusChip from '@/ui/StatusChip.vue';
import PinField from '../parts/PinField.vue';
import { router } from '../router';
import {
    choose,
    device,
    emptied,
    engine,
    people,
    person,
    personId,
    readPeople,
    sync,
    unlock,
} from '../state/app';
import { standing } from '../state/progress';
import { update } from '../state/update';
import { t } from '../words';

// Asks who is there and for their PIN. Records that are finished go on being sent meanwhile, for
// everybody who uses this device.
const pin = ref('');
const wrong = ref('');
const busy = ref(false);
const forgotten = ref(false);
const looks = ref(false);
const switching = ref(false);
const field = useTemplateRef<{ focus(): void }>('field');

/** Which page is behind the lock belongs to whoever was working. */
const owner = personId.value;

// ---- Waiting after wrong tries ----
const until = ref(0);
const now = ref(Date.now());
const left = computed(() => Math.max(0, Math.ceil((until.value - now.value) / 1000)));
const timer = setInterval(() => (now.value = Date.now()), 500);
onScopeDispose(() => clearInterval(timer));
const wait = (ms: number) => {
    now.value = Date.now();
    until.value = ms > 0 ? now.value + ms : 0;
};
const countdown = computed(() =>
    toLocalDigits(`${Math.floor(left.value / 60)}:${String(left.value % 60).padStart(2, '0')}`),
);
watch(person, (p) => wait(p?.waitMs ?? 0), { immediate: true });
// Not with the person's facts, which are read again after a wrong try: the reason must stay.
watch(personId, () => (pin.value = wrong.value = ''));

const locked = computed(() => person.value?.pinLocked ?? false);
const line = computed(() => (sync.value ? standing(sync.value) : null));

async function open() {
    if (busy.value || left.value > 0) return;
    if (!pin.value) {
        wrong.value = t('pin_empty');
        field.value?.focus();
        return;
    }
    busy.value = true;
    wrong.value = '';
    try {
        const same = personId.value === owner;
        await unlock(pin.value);
        if (!same) await router.replace('/');
    } catch (e) {
        pin.value = '';
        if (isCode(e, 'wrong_pin')) {
            const { triesLeft = 0, waitMs = 0 } = e.facts;
            wait(waitMs);
            wrong.value = triesLeft > 5 ? t('pin_wrong') : t('pin_wrong_left', { n: triesLeft });
        } else if (isCode(e, 'pin_wait')) wait(e.facts.waitMs ?? 0);
        else wrong.value = errorText(e);
        if (isCode(e, 'wrong_pin', 'pin_locked')) await readPeople();
    } finally {
        busy.value = false;
        if (!engine.value) field.value?.focus();
    }
}

/** News from the server open the store again; they come without the PIN. */
const connecting = ref(false);
async function connect() {
    connecting.value = true;
    await (await device().engine(personId.value)).sendNow();
    connecting.value = false;
}

async function change(p: Person) {
    switching.value = false;
    await choose(p.id);
    field.value?.focus();
}
</script>

<template>
    <CollectLayout>
        <template #bar>
            <AppBar :title="t('unlock')">
                <template #actions>
                    <IconButton
                        :icon="iconTranslate"
                        :label="t('language_and_looks')"
                        @click="looks = true"
                    />
                </template>
            </AppBar>
        </template>
        <div v-if="person" class="a-page a-lock">
            <Banner
                v-if="update.done"
                tone="success"
                closable
                :heading="t('updated')"
                @close="update.done = false"
                >{{ t('updated_text') }}</Banner
            >
            <Banner v-if="emptied" tone="warning" :heading="t('emptied')">{{ t('emptied_text') }}</Banner>
            <div class="a-who">
                <Avatar :name="person.name" />
                <div>
                    <p class="ui-title-s">{{ person.name || t('damaged_name') }}</p>
                    <p class="ui-muted">{{ person.siteName }}</p>
                </div>
                <Button v-if="people.length > 1" kind="text" @click="switching = true">{{
                    t('someone_else')
                }}</Button>
            </div>

            <Banner v-if="locked" tone="error" :heading="t('pin_lost')">
                {{ t('pin_lost_text') }}
                <template #actions>
                    <Button kind="text" to="/join">{{ t('enter_code') }}</Button>
                </template>
            </Banner>
            <template v-else>
                <Banner v-if="sync?.offlineTooLong" tone="warning" :heading="t('too_long')">
                    {{ t('too_long_text') }}
                    <template #actions>
                        <Button kind="text" :busy="connecting" @click="connect">{{
                            t('connect_now')
                        }}</Button>
                    </template>
                </Banner>
                <form class="ui-stack" novalidate @submit.prevent="open">
                    <PinField
                        ref="field"
                        v-model="pin"
                        keys
                        autofocus
                        enterkeyhint="go"
                        :label="t('pin')"
                        :error="wrong"
                    />
                    <p v-if="left" role="timer" class="ui-muted">
                        {{ t('pin_wait_left', { time: countdown }) }}
                    </p>
                    <Button
                        class="a-unlock"
                        kind="filled"
                        size="l"
                        type="submit"
                        :busy="busy"
                        :disabled="left > 0"
                        >{{ t('unlock') }}</Button
                    >
                </form>
                <div>
                    <Button kind="text" @click="forgotten = true">{{ t('pin_forgotten') }}</Button>
                </div>
            </template>
            <div v-if="line && sync?.unsent" class="ui-stack-s">
                <StatusChip :state="line.state">{{ line.text }}</StatusChip>
                <p class="ui-caption ui-muted">{{ t('locked_sending') }}</p>
            </div>
        </div>
    </CollectLayout>
    <BottomSheet v-model:open="switching" :title="t('who')">
        <ul class="ui-list">
            <ListRow
                v-for="p in people"
                :key="p.id"
                button
                :title="p.name || t('damaged_name')"
                :note="p.siteName"
                @press="change(p)"
            >
                <template #lead><Avatar :name="p.name" /></template>
                <template v-if="p.id === personId" #end>
                    <span class="ui-caption">{{ t('chosen') }}</span>
                </template>
            </ListRow>
            <ListRow to="/join" :icon="iconGroupAdd" :title="t('add_person')" />
        </ul>
    </BottomSheet>
    <BottomSheet v-model:open="forgotten" :title="t('pin_forgotten')">
        <p>{{ t('forgotten_nobody') }}</p>
        <p>{{ t('forgotten_what') }}</p>
        <Banner v-if="sync?.drafts" tone="warning">{{ t('forgotten_drafts', { n: sync.drafts }) }}</Banner>
        <template #actions>
            <Button @click="forgotten = false">{{ common('back') }}</Button>
            <Button kind="filled" to="/join">{{ t('enter_code') }}</Button>
        </template>
    </BottomSheet>
    <BottomSheet v-model:open="looks" :title="t('language_and_looks')"><AppearanceSettings /></BottomSheet>
</template>

<style>
.a-who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8) var(--kds-space-12);
}

.a-who > div {
    flex: 1 1 8rem;
    min-inline-size: 0;
}

.a-lock .a-unlock {
    max-inline-size: 22rem;
}
</style>
