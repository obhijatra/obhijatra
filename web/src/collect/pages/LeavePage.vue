<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { errorText } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconLogout, iconOutbox, iconSync } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import Screen from '../parts/Screen.vue';
import { router } from '../router';
import { engine, people, person, readPeople, remove, sync } from '../state/app';
import { useLive } from '../state/live';
import { whyWaiting } from '../state/progress';
import { t } from '../words';

// Takes one person and everything of theirs off this device. Finished records belong to the
// organisation, so it is refused while one of them has not arrived.
const page = useLive(['records', 'outbox'], async ({ records }) => ({
    drafts: (await records.list('draft')).length,
    sent: (await records.list('sent')).length,
}));
const unsent = computed(() => sync.value?.unsent ?? 0);
/** Pressing "Send now" does not help these. */
const attention = computed(() => sync.value?.attention ?? 0);
const waiting = computed(() => unsent.value - attention.value);
const busy = ref(false);
const problem = ref<string | null>(null);

async function send() {
    busy.value = true;
    await engine.value?.sendNow().finally(() => (busy.value = false));
}

async function leave() {
    problem.value = null;
    const { id, name } = person.value!;
    const done = await confirm({
        title: t('leave_ask', { name }),
        text: t('leave_text', { drafts: page.data?.drafts ?? 0, sent: page.data?.sent ?? 0 }),
        confirm: t('leave_yes'),
        danger: true,
    });
    if (!done) return;
    busy.value = true;
    try {
        await remove(id);
        showSnack(t('left', { name }));
        await router.replace(people.value.length ? '/' : '/join');
    } catch (e) {
        problem.value = errorText(e);
        // The store may be closed by now, and with it this page.
        if (!engine.value) showSnack(problem.value);
        await readPeople();
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <Screen :title="t('leave')" back="/more">
        <p>{{ t('leave_intro', { name: person?.name ?? '', site: person?.siteName ?? '' }) }}</p>
        <ul class="a-advice">
            <li>{{ t('leave_drafts', { n: page.data?.drafts ?? 0 }) }}</li>
            <li>{{ t('leave_sent', { n: page.data?.sent ?? 0 }) }}</li>
            <li>{{ t('leave_again') }}</li>
        </ul>
        <Banner v-if="attention > 0" tone="error" :heading="t('line_attention', { n: attention })">
            {{ t('leave_attention_text') }}
            <template #actions>
                <Button kind="text" :icon="iconOutbox" to="/outbox">{{ t('handed_in_back') }}</Button>
            </template>
        </Banner>
        <Banner v-if="sync && waiting > 0" tone="warning" :heading="t('leave_unsent', { n: waiting })">
            <p>{{ t('leave_unsent_text') }}</p>
            <p>{{ whyWaiting(sync) }}</p>
            <template #actions>
                <Button kind="text" :icon="iconSync" :busy="busy" @click="send">{{ t('send_now') }}</Button>
            </template>
        </Banner>
        <Banner v-if="problem" tone="error">{{ problem }}</Banner>
        <div class="a-actions">
            <Button kind="danger" :icon="iconLogout" :disabled="unsent > 0" :busy="busy" @click="leave">{{
                t('leave_yes')
            }}</Button>
        </div>
    </Screen>
</template>
