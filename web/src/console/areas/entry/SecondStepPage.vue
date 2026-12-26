<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import PlainFrame from '../../frame/PlainFrame.vue';
import SecondStepSetup from '../../parts/SecondStepSetup.vue';
import { nextFrom } from '../../router';
import { refresh, signOut } from '../../session';
import { t } from '../../words';

// The server asks this person for a second step; until they have it, nothing else opens.
const route = useRoute();
const router = useRouter();

async function done() {
    await refresh();
    await router.replace(nextFrom(route));
}
</script>

<template>
    <PlainFrame>
        <div>
            <h1 class="ui-headline-s" tabindex="-1">{{ t('second_step_add') }}</h1>
            <p class="ui-muted">{{ t('second_step_forced') }}</p>
        </div>
        <SecondStepSetup @done="done" />
        <template #below>
            <p class="c-aside">
                <Button kind="text" @click="signOut">{{ common('sign_out') }}</Button>
            </p>
        </template>
    </PlainFrame>
</template>
