<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute } from 'vue-router';
import type { DeviceCommand } from '@/lib/api/types.gen';
import { formatBytes, formatDate, formatDateTime, formatNumber, formatRelative } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import Icon from '@/ui/Icon.vue';
import { iconLock, iconReplay, iconWarning } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { deviceName } from '../../devices';
import { useAttempt } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { useTitle } from '../../title';
import { t } from '../../words';
import CutOff from './CutOff.vue';
import { useDevices } from './place';
import { adviceFor, problemsOf, problemText } from './problems';
import Resend from './Resend.vue';
import Wipe from './Wipe.vue';
import { d } from './words';

// One device: whose it is, what is wrong with it and what to do about that, and orders to it.
const place = useDevices();
const id = useRoute().params['device'] as string;
const device = useAsync((signal) => place.get(id, signal));
const x = computed(() => device.data!);
useTitle(() => (device.data ? deviceName(device.data) : d('device')));

const name = computed(() => deviceName(x.value));
const active = computed(() => x.value.status === 'active');
const asked = ref<'lock' | 'resend' | 'wipe' | 'cut'>();
const ordering = (what: typeof asked.value) =>
    useAttempt(() => device.data, { open: () => asked.value === what, read: () => device.run() });
const orders = { lock: ordering('lock'), resend: ordering('resend'), wipe: ordering('wipe') };

/** What is on it, as it said itself; the last three only when there are any. */
const records = computed(() => {
    const { report, arriving, refused, chain_gaps: missing } = x.value;
    const rows = [
        {
            name: d('unsent'),
            text: d('unsent_since', {
                n: report.unsent,
                when: formatDate(report.oldest_unsent || report.at),
            }),
        },
        { name: d('drafts'), text: formatNumber(report.drafts) },
    ];
    for (const [key, n] of [
        ['arriving', arriving],
        ['refused', refused],
        ['missing', missing],
    ] as const)
        if (n) rows.push({ name: d(key), text: formatNumber(n) });
    return rows;
});
const facts = computed(() =>
    [
        { name: d('app_kind'), text: t(x.value.platform === 'android' ? 'device_android' : 'device_web') },
        { name: d('model'), text: x.value.model },
        { name: d('system'), text: x.value.os },
        { name: d('app'), text: x.value.app },
        { name: d('connected'), text: formatDateTime(x.value.enrolled_at) },
        {
            name: d('seen'),
            text: x.value.last_seen_at ? formatDateTime(x.value.last_seen_at) : d('seen_never'),
        },
        { name: d('free'), text: x.value.report.free_bytes ? formatBytes(x.value.report.free_bytes) : '' },
    ].filter((f) => f.text),
);

function orderName(c: DeviceCommand): string {
    if (c.type === 'wipe') return d(c.records === 'drop' ? 'order_wipe_drop' : 'order_wipe_send');
    return d(c.type === 'lock' ? 'order_lock' : 'order_resend');
}
function orderState(c: DeviceCommand): string {
    if (c.result === 'replaced' || c.result === 'cancelled') return d(`state_${c.result}`);
    if (c.result === 'failed') return d('state_failed', { when: formatRelative(c.finished_at) });
    if (c.result) return d('state_done', { when: formatRelative(c.finished_at) });
    if (c.delivered_at) return d('state_delivered', { when: formatRelative(c.delivered_at) });
    return d('state_waiting', { when: formatRelative(c.created_at) });
}

async function done(said: string) {
    asked.value = undefined;
    showSnack(said);
    await device.run();
}
async function lock() {
    asked.value = 'lock';
    const yes = await confirm({
        title: d('lock_title', { device: name.value }),
        text: d('lock_text', { name: x.value.person_name }),
        confirm: d('lock'),
        work: () => place.order(id, { type: 'lock' }, orders.lock),
    });
    asked.value = undefined;
    if (yes) await done(d('ordered'));
}
</script>

<template>
    <AsyncView :of="device">
        <PageHeader :title="name" :note="x.person_name" :above="place.above" />
        <Banner
            v-if="!active"
            class="c-after-head"
            tone="neutral"
            :heading="d('is_off', { when: formatDate(x.revoked_at) })"
        >
            {{ d(x.refuse_records ? 'is_off_refused' : 'is_off_held') }}
            <template v-if="place.may" #actions>
                <Button @click="asked = 'cut'">{{ d('is_off_change') }}</Button>
            </template>
        </Banner>
        <PageSection v-if="problemsOf(x).length" :heading="d('look')" :text="d('look_text')">
            <ul class="c-problems">
                <li v-for="p in problemsOf(x)" :key="p">
                    <Icon :icon="iconWarning" />
                    <div class="ui-stack-s">
                        <p class="ui-strong">{{ problemText(p) }}</p>
                        <p>{{ adviceFor(p, x) }}</p>
                        <div v-if="p === 'records_missing' && active && place.may">
                            <Button :icon="iconReplay" @click="asked = 'resend'">{{ d('resend') }}</Button>
                        </div>
                    </div>
                </li>
            </ul>
        </PageSection>
        <PageSection
            :heading="d('records')"
            :text="
                x.report.at ? d('records_when', { when: formatRelative(x.report.at) }) : d('records_never')
            "
        >
            <dl v-if="x.report.at" class="c-facts">
                <template v-for="r in records" :key="r.name">
                    <dt>{{ r.name }}</dt>
                    <dd>{{ r.text }}</dd>
                </template>
            </dl>
            <p v-else>{{ d('unknown') }}</p>
        </PageSection>
        <PageSection :heading="d('facts')">
            <dl class="c-facts">
                <dt>{{ d('person') }}</dt>
                <dd>
                    <Anchor :to="place.personAt(x.person)">{{ x.person_name }}</Anchor>
                </dd>
                <template v-for="f in facts" :key="f.name">
                    <dt>{{ f.name }}</dt>
                    <dd>{{ f.text }}</dd>
                </template>
            </dl>
        </PageSection>
        <PageSection
            v-if="x.commands.length || (place.may && active)"
            :heading="d('orders')"
            :text="d('orders_text')"
        >
            <ul v-if="x.commands.length" class="c-orders">
                <li v-for="c in x.commands" :key="c.id">
                    <p class="ui-strong">{{ orderName(c) }}</p>
                    <p class="ui-caption ui-muted c-first-upper">{{ orderState(c) }}</p>
                </li>
            </ul>
            <div v-if="place.may && active" class="ui-cluster">
                <Button :icon="iconReplay" @click="asked = 'resend'">{{ d('resend') }}</Button>
                <Button :icon="iconLock" @click="lock">{{ d('lock') }}</Button>
            </div>
        </PageSection>
        <template v-if="place.may">
            <PageSection v-if="active" :heading="d('disconnect')" :text="d('disconnect_text')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="asked = 'cut'">{{
                        d('disconnect')
                    }}</Button>
                </div>
            </PageSection>
            <PageSection :heading="d('wipe')" :text="d('wipe_text')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="asked = 'wipe'">{{
                        d('wipe')
                    }}</Button>
                </div>
            </PageSection>
        </template>
        <Resend
            v-if="asked === 'resend'"
            :attempt="orders.resend"
            :save="(since, attempt) => place.order(id, { type: 'resend', since }, attempt)"
            @close="asked = undefined"
            @done="done(d('ordered'))"
        />
        <Wipe
            v-if="asked === 'wipe'"
            :attempt="orders.wipe"
            :device="x"
            :save="(records, attempt) => place.order(id, { type: 'wipe', records }, attempt)"
            @close="asked = undefined"
            @done="done(d('ordered'))"
        />
        <CutOff
            v-if="asked === 'cut'"
            :device="x"
            :save="(refuse) => place.cut(id, refuse)"
            @close="asked = undefined"
            @done="done(active ? d('disconnected', { device: name }) : d('late_saved'))"
        />
    </AsyncView>
</template>

<style>
.c-problems,
.c-orders {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    padding: 0;
    list-style: none;
}

.c-orders {
    gap: var(--kds-space-12);
}

.c-problems > li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--kds-space-12);
}

.c-problems .ui-icon {
    color: var(--kds-color-warning);
}

.c-facts {
    display: grid;
    grid-template-columns: min(13rem, 40%) minmax(0, 1fr);
    gap: var(--kds-space-8) var(--kds-space-24);
}

.c-facts > dt {
    color: var(--kds-color-on-surface-variant);
}

.c-facts > dd {
    margin: 0;
    overflow-wrap: anywhere;
}
</style>
