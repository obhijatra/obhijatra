<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useAsync } from '@/ui/use/async';
import { call } from '@/lib/api/client';
import type { FormOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import { fingerprintOf } from '@/lib/fingerprint';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import { confirm } from '@/ui/dialogs';
import { iconKey, iconLock, iconPersonAdd } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import { showSnack } from '@/ui/snackbar';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import KeyMaker from '../../parts/KeyMaker.vue';
import { k } from '../../parts/keys';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { person } from '../../session';
import AddHolder from './AddHolder.vue';
import { fetchForm, useForm } from './form';
import { f } from './words';

// Who can read the answers of a form: this server as well, or only the people who hold a key.
const context = useForm();
const { project } = useProject();
const path = { form: context.form.id };
const on = computed(() => context.form.encryption.mode === 'e2ee');
const active = project.status !== 'archived';

/** The most keys a form can have (contracts/osp-v1.md). */
const MOST = 9;

interface Holder {
    recipient: string;
    name: string;
    fingerprint: string;
}

const holders = ref<Holder[]>([]);

/** The key holders by their key, with the form they belong to. */
interface Held {
    revision: string;
    form: FormOut;
    holders: Record<string, Holder>;
}
async function held(form: FormOut): Promise<Held> {
    const { mode, recipients = [], holders: names = [] } = form.encryption;
    const all = (mode === 'e2ee' ? recipients : []).map(async (recipient, i) => ({
        recipient,
        name: names[i] ?? '',
        fingerprint: isSecureContext ? await fingerprintOf(recipient) : '',
    }));
    return { revision: form.revision, form, holders: byKey(await Promise.all(all)) };
}
const byKey = (all: readonly Holder[]) => Object.fromEntries(all.map((h) => [h.recipient, h]));

const send = async (form: FormOut, mode: string, of: readonly Holder[]) => {
    const saved = await call('PUT /api/v1/forms/{form}/encryption', {
        path,
        body: {
            mode,
            ...(of.length && { recipients: of.map((h) => h.recipient), holders: of.map((h) => h.name) }),
            revision: form.revision,
        },
    });
    context.set(saved);
    return held(saved);
};

const whole = useWhole<Held['holders'], Held>({
    parts: () => [
        {
            label: f('holders'),
            of: (x) =>
                Object.values(x).map((h) => `${h.name || f('holder_unnamed')} ${h.fingerprint}`.trim()),
        },
    ],
    values: (x) => x.holders,
    read: () => byKey(holders.value),
    write: (x) => (holders.value = Object.values(x)),
    fetch: async () => held(await fetchForm(context)),
    send: (values, { form }) => send(form, 'e2ee', Object.values(values)),
});
void held(context.form).then(whole.offer);

/** A form that changes shared lists cannot be encrypted like this: the server could not read them. */
const version = useAsync(async (signal) =>
    context.form.version_id
        ? call('GET /api/v1/forms/{form}/versions/{version}', {
              path: { ...path, version: context.form.version_id },
              signal,
          })
        : null,
);
const writesLists = computed(() => [...new Set((version.data?.schema?.entities ?? []).map((e) => e.list))]);

const adding = ref<'make' | 'known' | null>(null);
const failure = ref<string>();
function add(key: Holder) {
    adding.value = null;
    failure.value = undefined;
    if (holders.value.some((h) => h.recipient === key.recipient)) failure.value = k('twice');
    else holders.value = [...holders.value, key];
}

const read = ref(false);
const form = useSubmit(
    [],
    async () => {
        await whole.save();
        showSnack(f('encryption_saved'));
    },
    () => ({
        holders: holders.value.length ? undefined : f('holders_none'),
        read: on.value || read.value ? undefined : f('read_first'),
    }),
);
useUnsaved(() => whole.dirty);
const open = computed(() => !on.value || whole.dirty || whole.changes.length > 0);

const drop = (h: Holder) => {
    holders.value = holders.value.filter((x) => x !== h);
};

async function switchOff() {
    const done = await confirm({
        title: f('off_title'),
        text: f('off_text'),
        confirm: f('off'),
        danger: true,
        work: async () => whole.take(await send(await fetchForm(context), 'sealed', [])),
    });
    if (done) showSnack(f('off_done'));
}

const LOST = [
    'lost_tables',
    'lost_export',
    'lost_correct',
    'lost_lists',
    'lost_rows',
    'lost_programs',
] as const;
</script>

<template>
    <Banner v-if="on" tone="success" :icon="iconLock" :heading="f('is_on')" class="c-after-head">
        {{ f('is_on_text') }}
    </Banner>
    <Banner v-else tone="info" :heading="f('is_off')" class="c-after-head">{{ f('is_off_text') }}</Banner>
    <Banner v-if="writesLists.length" tone="warning" :heading="f('writes_lists')" class="c-after-head">
        {{ f('writes_lists_text', { lists: writesLists.join(', ') }) }}
    </Banner>
    <template v-else>
        <PageSection v-if="!on" :heading="f('lost')" :text="f('lost_text')">
            <ul class="form-points">
                <li v-for="x in LOST" :key="x">{{ f(x) }}</li>
            </ul>
            <p class="ui-muted">{{ f('still_seen') }}</p>
        </PageSection>
        <PageSection :heading="f('holders')" :text="f('holders_text', { most: MOST })">
            <ul v-if="holders.length" class="ui-list" :aria-label="f('holders')">
                <ListRow
                    v-for="h in holders"
                    :key="h.recipient"
                    :icon="iconKey"
                    :title="h.name || f('holder_unnamed')"
                >
                    <template #note>
                        <code class="form-fingerprint" translate="no">{{ h.fingerprint }}</code>
                    </template>
                    <template v-if="active && (holders.length > 1 || !on)" #end>
                        <Button kind="text" :aria-label="f('holder_drop', { name: h.name })" @click="drop(h)">
                            {{ common('remove') }}
                        </Button>
                    </template>
                </ListRow>
            </ul>
            <p v-else class="ui-muted">{{ f('holders_empty') }}</p>
            <Banner v-if="holders.length === 1" tone="warning">{{ f('holders_one') }}</Banner>
            <template v-if="active && holders.length < MOST">
                <div v-if="!adding" class="ui-cluster">
                    <Button
                        :kind="holders.length ? 'outlined' : 'tonal'"
                        :icon="iconKey"
                        @click="adding = 'make'"
                    >
                        {{ k('make') }}
                    </Button>
                    <Button :icon="iconPersonAdd" @click="adding = 'known'">{{ f('holder_known') }}</Button>
                </div>
                <div v-else class="form-adding">
                    <KeyMaker
                        v-if="adding === 'make'"
                        :holder="holders.length ? '' : person().name"
                        :use="f('holder_add')"
                        @made="({ holder, ...key }) => add({ ...key, name: holder })"
                        @stop="adding = null"
                    />
                    <AddHolder v-else @add="add" @stop="adding = null" />
                </div>
            </template>
            <Banner v-if="failure" tone="error">{{ failure }}</Banner>
        </PageSection>
        <PageSection
            v-if="active && open"
            :heading="f(on ? 'apply' : 'turn_on')"
            :text="f(on ? 'apply_text' : 'turn_on_text')"
        >
            <form class="ui-stack-l" novalidate @submit.prevent="form.submit">
                <Banner v-if="!on && context.form.records !== 0" tone="warning">
                    {{
                        context.form.records === null
                            ? f('may_have_records')
                            : f('has_records', { n: context.form.records })
                    }}
                </Banner>
                <Checkbox
                    v-if="!on"
                    v-model="read"
                    :label="f('turn_on_read')"
                    :hint="f('turn_on_read_hint')"
                    :error="form.errors['read']"
                />
                <p v-if="form.errors['holders']" class="c-error" role="alert">{{ form.errors['holders'] }}</p>
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <Button kind="filled" type="submit" :icon="iconLock" :busy="form.busy">
                        {{ f(on ? 'apply_do' : 'turn_on_do') }}
                    </Button>
                    <Button v-if="on" kind="text" @click="whole.take(whole.seen!)">{{
                        common('cancel')
                    }}</Button>
                </div>
            </form>
        </PageSection>
        <template v-if="!open">
            <PageSection :heading="f('compare')" :text="f('compare_text')">
                <p>{{ f('compare_how') }}</p>
            </PageSection>
            <PageSection :heading="f('reading')" :text="f('reading_text')">
                <ol class="c-steps">
                    <li>{{ f('reading_open') }}</li>
                    <li>{{ f('reading_key') }}</li>
                    <li>{{ f('reading_close') }}</li>
                </ol>
                <div>
                    <Button kind="text" class="c-flush" to="/keys">{{ f('keys_check') }}</Button>
                </div>
            </PageSection>
            <PageSection
                v-if="active"
                :heading="f('off')"
                :text="f(context.form.records ? 'off_never' : 'off_text')"
            >
                <div v-if="!context.form.records">
                    <Button kind="danger-text" class="c-flush" @click="switchOff">{{ f('off') }}</Button>
                </div>
            </PageSection>
        </template>
    </template>
</template>

<style>
.form-fingerprint {
    font-size: var(--kds-type-label-size);
}

.form-adding {
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
}
</style>
