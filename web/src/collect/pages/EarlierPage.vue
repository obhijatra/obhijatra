<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { isCode } from '@/device';
import { errorText, formatDate, formatNumber } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconCheckCircle, iconInfo } from '@/ui/icons/icons';
import ProgressBar from '@/ui/ProgressBar.vue';
import { showSnack } from '@/ui/snackbar';
import PinField from '../parts/PinField.vue';
import Screen from '../parts/Screen.vue';
import { router } from '../router';
import { device, personId } from '../state/app';
import { earlier, readEarlier } from '../state/earlier';
import { t } from '../words';

// Somebody who joined again finds here what they had before. Only they can say that it is theirs, and
// only the PIN of that time opens the drafts. Nothing is lost by coming back to this later.
void readEarlier();
const old = computed(() => earlier.value[0]);
/** The server did not know who this was, so the person has to say it. */
const claimed = ref('');
const asksWho = computed(
    () => old.value?.account === 'other' && !old.value.agreed && claimed.value !== old.value.id,
);
const forgotten = ref(false);
const pin = ref('');
const wrong = ref('');
const problem = ref<string | null>(null);
const busy = ref(false);
const done = ref<{ part: number; whole: number } | null>(null);
watch(
    () => old.value?.id,
    () => {
        forgotten.value = false;
        pin.value = wrong.value = '';
    },
);

async function run(work: (id: string) => Promise<unknown>) {
    if (!old.value) return;
    busy.value = true;
    problem.value = null;
    wrong.value = '';
    try {
        await work(old.value.id);
        await readEarlier();
        // What stays for want of the PIN is found under More.
        if (earlier.value.every((e) => e.agreed)) await router.replace('/');
    } catch (e) {
        if (isCode(e, 'wrong_pin', 'pin_wait', 'pin_locked')) wrong.value = errorText(e);
        else problem.value = errorText(e);
        // Too many wrong PINs change what is possible.
        await readEarlier();
    } finally {
        busy.value = false;
        done.value = null;
    }
}
const bring = () =>
    run(async (id) => {
        const open = async () => {
            await device().openEarlier(id, pin.value);
            await device().bringOver(id, personId.value, {
                onProgress: (part, whole) => (done.value = { part, whole }),
            });
        };
        await open().catch((e: unknown) => {
            // The office may have had the old store locked in this moment. It asks for the PIN that was just given.
            if (!isCode(e, 'locked')) throw e;
            return open();
        });
        showSnack(t('earlier_done'));
    });
const bringFinished = () => run((id) => device().bringOver(id, personId.value, { withoutPin: true }));
const notMine = () => run((id) => device().notSame(id, personId.value));
</script>

<template>
    <Screen :title="t('earlier')" back="/">
        <div v-if="old" class="a-page">
            <p class="a-intro">{{ t('earlier_intro') }}</p>
            <dl class="a-facts">
                <template v-if="old.name">
                    <dt>{{ t('earlier_name') }}</dt>
                    <dd>{{ old.name }}</dd>
                </template>
                <dt>{{ t('waiting') }}</dt>
                <dd>
                    {{ formatNumber(old.waiting) }}
                    <template v-if="old.waiting">{{
                        t('earlier_when', {
                            from: formatDate(old.finishedFrom),
                            to: formatDate(old.finishedTo),
                        })
                    }}</template>
                </dd>
                <dt>{{ t('drafts') }}</dt>
                <dd>{{ formatNumber(old.drafts) }}</dd>
            </dl>

            <section v-if="asksWho" class="a-section">
                <h2 class="ui-title-s">{{ t('earlier_who') }}</h2>
                <p>{{ t('earlier_who_text') }}</p>
                <div class="a-actions">
                    <Button :busy="busy" @click="notMine">{{ t('earlier_not_me') }}</Button>
                    <Button kind="filled" :disabled="busy" @click="claimed = old.id">{{
                        t('earlier_me')
                    }}</Button>
                </div>
            </section>
            <form v-else-if="old.canOpen && !forgotten" class="ui-stack" novalidate @submit.prevent="bring">
                <PinField
                    v-model="pin"
                    :label="t('earlier_pin')"
                    :hint="t('earlier_pin_hint')"
                    :error="wrong"
                    :disabled="busy"
                />
                <ProgressBar
                    v-if="done"
                    :label="t('earlier_moving')"
                    :value="done.part"
                    :max="done.whole"
                    :amount="t('part_of', { part: formatNumber(done.part), whole: formatNumber(done.whole) })"
                />
                <div class="a-actions">
                    <Button kind="text" :disabled="busy" @click="forgotten = true">{{
                        t('pin_forgotten')
                    }}</Button>
                    <Button kind="filled" type="submit" :busy="busy">{{ t('earlier_bring') }}</Button>
                </div>
            </form>
            <section v-else class="ui-stack">
                <p>{{ t(old.waiting ? 'earlier_without_pin' : 'earlier_nothing') }}</p>
                <div class="a-actions">
                    <Button v-if="old.canOpen" kind="text" :disabled="busy" @click="forgotten = false">{{
                        t('earlier_remember')
                    }}</Button>
                    <Button kind="filled" :busy="busy" @click="bringFinished">{{
                        t(old.waiting ? 'earlier_bring_finished' : 'earlier_leave')
                    }}</Button>
                </div>
            </section>
            <Banner v-if="problem" tone="error">{{ problem }}</Banner>
            <div>
                <Button kind="text" to="/">{{ t('earlier_later') }}</Button>
            </div>
        </div>
        <!-- Nothing may be left because the office had it deleted when it was to be brought here. -->
        <EmptyState
            v-else
            :icon="problem ? iconInfo : iconCheckCircle"
            :heading="t('earlier_none')"
            :text="problem ?? t('earlier_none_text')"
        >
            <template #actions>
                <Button to="/">{{ t('to_forms') }}</Button>
            </template>
        </EmptyState>
    </Screen>
</template>
