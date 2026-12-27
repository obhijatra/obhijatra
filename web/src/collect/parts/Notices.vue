<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { type Notice, notices, putAway } from '../state/notices';
import { update } from '../state/update';
import { t } from '../words';

// Two at once at most: a wall of warnings is read by nobody.
const most = 2;
const all = ref(false);
const shown = computed(() => (all.value ? notices.value : notices.value.slice(0, most)));
const busy = ref('');

async function run(n: Notice) {
    busy.value = n.id;
    await n.action?.run?.();
    busy.value = '';
}
</script>

<template>
    <div v-if="notices.length" class="ui-stack-s">
        <Banner
            v-for="n in shown"
            :key="n.id"
            :tone="n.tone"
            :heading="n.heading"
            :closable="n.closable"
            @close="putAway(n.id)"
        >
            {{ n.text }}
            <strong v-if="update.blocked && n.id.startsWith('update')">{{ t('update_other_tab') }}</strong>
            <template v-if="n.action" #actions>
                <Button v-if="n.action.to" kind="text" :to="n.action.to">{{ n.action.label }}</Button>
                <Button v-else-if="n.action.href" kind="text" :href="n.action.href">{{
                    n.action.label
                }}</Button>
                <Button v-else kind="text" :busy="busy === n.id" @click="run(n)">{{ n.action.label }}</Button>
            </template>
        </Banner>
        <Button v-if="!all && notices.length > most" kind="text" @click="all = true">{{
            t('notices_more', { n: notices.length - most })
        }}</Button>
    </div>
</template>
