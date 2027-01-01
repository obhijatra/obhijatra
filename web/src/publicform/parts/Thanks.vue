<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatBytes } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconAdd, iconCheckCircle, iconCloudSync, iconError } from '@/ui/icons/icons';
import ProgressBar from '@/ui/ProgressBar.vue';
import { another, outbox, page } from '../state';
import { w, whyText } from '../words';
import FollowLink from './FollowLink.vue';
import SumForm from './SumForm.vue';

// After sending: whether the answers have arrived, and if not, what happens with them.
const opening = computed(() => page.opening!);
const parcel = computed(() => page.parcel);
const sent = computed(() => parcel.value?.state === 'sent');
const sum = computed(() => {
    const s = outbox.view.sum;
    return s && s.link === parcel.value?.link ? s.sum : null;
});
const words = computed(() => {
    const p = parcel.value;
    if (!p || p.state === 'sending') return w('state_sending');
    if (p.state === 'sent') return w('state_sent');
    if (p.state === 'refused') return w('state_refused');
    if (sum.value) return w('state_sum');
    return p.why ? w('state_waiting') : w('state_sending');
});
const icon = computed(() =>
    sent.value ? iconCheckCircle : parcel.value?.state === 'refused' ? iconError : iconCloudSync,
);
</script>

<template>
    <div class="f-thanks">
        <Icon :class="['f-thanks-mark', `f-thanks-${parcel?.state ?? 'sending'}`]" :icon="icon" size="l" />
        <h2 class="ui-headline-s" tabindex="-1" data-fill-focus>
            {{ parcel?.state === 'refused' ? w('state_refused') : w('thanks') }}
        </h2>
        <p v-if="opening.thanks && parcel?.state !== 'refused'" class="f-text" dir="auto">
            {{ opening.thanks }}
        </p>
        <p role="status">{{ parcel?.state === 'refused' ? whyText(parcel.why) : words }}</p>
        <ProgressBar
            v-if="parcel?.state === 'sending' && parcel.total"
            class="f-thanks-bar"
            :label="w('state_sending')"
            hide-label
            :value="parcel.sent"
            :max="parcel.total"
            :amount="w('sent_part', { sent: formatBytes(parcel.sent), total: formatBytes(parcel.total) })"
        />
        <SumForm v-if="sum" class="f-thanks-sum" :sum="sum" />
        <div class="f-thanks-actions">
            <FollowLink v-if="sent && opening.follow" :to="opening.follow" />
            <Button v-if="opening.mode === 'open'" :icon="iconAdd" @click="another">{{
                w('another')
            }}</Button>
        </div>
    </div>
</template>
