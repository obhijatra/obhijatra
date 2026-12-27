<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Me } from '@/lib/api/types.gen';
import Icon from '@/ui/Icon.vue';
import { iconSmartphone } from '@/ui/icons/icons';
import { moveFocusTo } from '@/ui/use/focus';
import PlainFrame from '../../frame/PlainFrame.vue';
import SignInForm from '../../frame/SignInForm.vue';
import { nextFrom } from '../../router';
import { enter } from '../../session';
import { t } from '../../words';

const route = useRoute();
const router = useRouter();
const step = ref<'password' | 'code'>('password');
const heading = computed(() => t(step.value === 'code' ? 'code_title' : 'sign_in_title'));

async function done(who: Me) {
    await enter(who);
    await router.replace(nextFrom(route));
    void moveFocusTo(() => document.querySelector('h1'));
}
</script>

<template>
    <PlainFrame>
        <div>
            <h1 class="ui-headline-s" tabindex="-1">{{ heading }}</h1>
            <p class="ui-muted">{{ t(step === 'code' ? 'code_text' : 'sign_in_text') }}</p>
        </div>
        <SignInForm @done="done" @step="step = $event" />
        <p v-if="step === 'password'" class="ui-caption ui-muted">{{ t('forgot') }}</p>
        <template #below>
            <div class="c-aside">
                <Icon :icon="iconSmartphone" />
                <p>
                    {{ t('collect_text') }} <a href="/collect/">{{ t('collect_open') }}</a>
                </p>
            </div>
        </template>
    </PlainFrame>
</template>
