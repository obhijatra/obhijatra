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
    return s && s.link === parcel.value?.link ? s : null;
});
const words = computed(() => {
    const p = parcel.value;
    if (!p || p.state === 'sending') return w('state_sending');
    if (p.state === 'sent') return w('state_sent');
    if (sum.value) return w('state_sum');
    if (!p.why) return w('state_sending');
    return w(p.loose ? 'state_waiting_here' : 'state_waiting');
});
/** What the page says instead of thanking: the answers have not arrived and will not by themselves. */
const failed = computed(() => {
    const p = parcel.value;
    if (p?.state === 'refused') return { title: w('state_refused'), text: whyText(p.why) };
    return p?.state === 'deleted' ? { title: w('state_deleted'), text: w('state_deleted_text') } : null;
});
const icon = computed(() => (sent.value ? iconCheckCircle : failed.value ? iconError : iconCloudSync));
</script>

<template>
    <div class="f-thanks">
        <Icon :class="['f-thanks-mark', `f-thanks-${parcel?.state ?? 'sending'}`]" :icon="icon" size="l" />
        <h2 class="ui-headline-s" tabindex="-1" data-fill-focus>{{ failed?.title ?? w('thanks') }}</h2>
        <p v-if="opening.thanks && !failed" class="f-text" dir="auto">{{ opening.thanks }}</p>
        <p role="status">{{ failed?.text ?? words }}</p>
        <ProgressBar
            v-if="parcel?.state === 'sending' && parcel.total"
            class="f-thanks-bar"
            :label="w('state_sending')"
            hide-label
            :value="parcel.sent"
            :max="parcel.total"
            :amount="w('sent_part', { sent: formatBytes(parcel.sent), total: formatBytes(parcel.total) })"
        />
        <SumForm v-if="sum" class="f-thanks-sum" :asked="sum" />
        <div class="f-thanks-actions">
            <FollowLink v-if="sent && opening.follow" :to="opening.follow" />
            <Button v-if="opening.mode === 'open'" :icon="iconAdd" @click="another">{{
                w('another')
            }}</Button>
        </div>
    </div>
</template>
