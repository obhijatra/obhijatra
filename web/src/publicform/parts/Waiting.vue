<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatDateTime } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { showSnack } from '@/ui/snackbar';
import { look, outbox, page, sumHere } from '../state';
import type { Parcel } from '../outbox';
import { w, whyText } from '../words';
import SumForm from './SumForm.vue';

// Finished answers that the server does not have yet, from this link or from another.
const parcels = computed(() =>
    outbox.view.parcels.filter((p) => p.state !== 'sent' && p.state !== 'deleted'),
);
/** Before the first question of the form stands the same sum already, and solving that one serves both. */
const sum = computed(() => {
    const asked = outbox.view.sum;
    return page.stage === 'door' && sumHere()?.link === asked?.link ? null : asked;
});

const line = (p: Parcel): string => {
    if (p.state === 'sending' || !p.why) return w('state_sending');
    return p.why === 'pass_needed' ? w('state_sum') : whyText(p.why);
};
const discard = ({ id, left }: Parcel) =>
    confirm({
        title: w(left ? 'waiting_delete_here' : 'waiting_delete_ask'),
        text: w(left ? 'waiting_delete_left' : 'waiting_delete_text'),
        confirm: w('draft_delete'),
        danger: true,
        async work() {
            const there = await outbox.remove(id);
            // It was faster than the person who pressed.
            if (there === 'yes') showSnack(w('deleted_sent'));
            else if (there === 'maybe' && !left) showSnack(w('deleted_left'));
            // A link that takes one record is free again.
            if (page.stage === 'answered') await look();
        },
    });
const retry = (p: Parcel) => (p.state === 'refused' ? outbox.retry(p.id) : outbox.now());
</script>

<template>
    <section v-if="parcels.length" class="ui-stack f-waiting">
        <h2 class="ui-title">{{ w('waiting_title', { n: parcels.length }) }}</h2>
        <ul class="f-rows">
            <li v-for="p in parcels" :key="p.id" class="f-row">
                <span class="f-row-text">
                    <strong dir="auto">{{ p.title }}</strong>
                    <span class="ui-caption">{{
                        w('waiting_from', { when: formatDateTime(p.finished) })
                    }}</span>
                    <span role="status">{{ line(p) }}</span>
                </span>
                <span class="f-row-actions">
                    <Button kind="tonal" :busy="p.state === 'sending'" @click="retry(p)">{{
                        common('try_again')
                    }}</Button>
                    <Button kind="danger-text" @click="discard(p)">{{ w('draft_delete') }}</Button>
                </span>
            </li>
        </ul>
        <SumForm v-if="sum" :asked="sum" />
    </section>
</template>
