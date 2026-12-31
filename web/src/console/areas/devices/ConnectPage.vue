<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef } from 'vue';
import { useRoute } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import { common, errorText } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconGroup, iconPrint } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import Select from '@/ui/Select.vue';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import PeopleChoice from '../../parts/PeopleChoice.vue';
import { collects } from '../people/roles';
import JoinCard, { type Card } from './JoinCard.vue';
import { useDevices } from './place';
import { d } from './words';

// Makes a code for each of several people and shows them as a sheet to print: for one phone, or for
// a training with many.
const MOST = 100;
const place = useDevices();
const people = useAsync(async (signal) => {
    const [all, { roles }] = await Promise.all([place.people(signal), call('GET /api/v1/roles', { signal })]);
    const active = all.filter((x) => x.status === 'active').sort((a, b) => a.name.localeCompare(b.name));
    return { people: active, roles };
});

const asked = useRoute().query['person'];
const chosen = ref(new Set<string>(typeof asked === 'string' ? [asked] : []));
/** Who has nothing to collect with yet. Others may look at data only, and need no device for that. */
const without = computed(() =>
    (people.data?.people ?? []).filter((x) => x.devices === 0 && collects(x, people.data?.roles ?? [])),
);

const hours = ref(24);
const problem = ref<string>();
const busy = ref(false);
const step = ref({ at: 0, of: 0 });
const cards = shallowRef<Card[]>([]);
const missed = shallowRef<{ person: Person; why: string }[]>([]);
const sheet = useTemplateRef<HTMLElement>('sheet');

async function make(who: Person[]) {
    problem.value = !who.length
        ? d('connect_none_chosen')
        : who.length > MOST
          ? d('connect_most', { n: MOST })
          : undefined;
    if (problem.value) return;
    busy.value = true;
    missed.value = [];
    for (const [i, person] of who.entries()) {
        step.value = { at: i, of: who.length };
        try {
            const made = await place.code(person.id, hours.value);
            cards.value = [...cards.value, { person: person.id, name: person.name, ...made }];
        } catch (e) {
            // Without a connection or the password, the others will not work either.
            const over = e instanceof ApiError && (e.status === 0 || e.code === 'confirm_password');
            const rest = over ? who.slice(i) : [person];
            // Who holds the phone can do whatever its person can, so nobody connects one for a person who may do more.
            const more = e instanceof ApiError && e.code === 'not_allowed';
            const why = more ? d('missed_more') : errorText(e);
            missed.value = [...missed.value, ...rest.map((x) => ({ person: x, why }))];
            if (over) break;
        }
    }
    busy.value = false;
    await nextTick();
    sheet.value?.focus();
}
const start = () => make((people.data?.people ?? []).filter((x) => chosen.value.has(x.id)));
function again() {
    cards.value = [];
    missed.value = [];
    chosen.value = new Set();
}
const print = () => window.print();
</script>

<template>
    <PageHeader class="ui-no-print" :title="d('connect')" :note="d('connect_text')" :above="place.above" />
    <div v-if="busy" class="c-form">
        <ProgressBar :label="d('making')" :value="step.at" :max="step.of" />
    </div>
    <section
        v-else-if="cards.length || missed.length"
        ref="sheet"
        class="c-sheet"
        tabindex="-1"
        :aria-label="d('sheet', { n: cards.length })"
    >
        <div class="ui-no-print ui-stack">
            <Banner v-if="missed.length" tone="error" :heading="d('missed', { n: missed.length })">
                <ul class="c-missed">
                    <li v-for="m in missed" :key="m.person.id">
                        {{ d('missed_one', { name: m.person.name, why: m.why }) }}
                    </li>
                </ul>
                <template #actions>
                    <Button @click="make(missed.map((m) => m.person))">{{ common('try_again') }}</Button>
                </template>
            </Banner>
            <template v-if="cards.length">
                <h2 class="ui-title">{{ d('sheet', { n: cards.length }) }}</h2>
                <p class="ui-prose">{{ d('sheet_text') }}</p>
            </template>
            <div class="ui-cluster">
                <Button v-if="cards.length" kind="filled" :icon="iconPrint" @click="print">
                    {{ d('print') }}
                </Button>
                <Button @click="again">{{ d('others') }}</Button>
            </div>
        </div>
        <ul v-if="cards.length" class="c-cards">
            <JoinCard v-for="c in cards" :key="c.code" :card="c" />
        </ul>
    </section>
    <AsyncView v-else v-slot="{ data }" :of="people">
        <EmptyState
            v-if="!data.people.length"
            :icon="iconGroup"
            :heading="d('connect_nobody')"
            :text="d('connect_nobody_text')"
        />
        <form v-else novalidate @submit.prevent="start">
            <PageSection
                :heading="d('connect_who')"
                :text="d(place.project ? 'connect_who_text' : 'connect_who_site')"
            >
                <PeopleChoice
                    v-model="chosen"
                    :people="data.people"
                    :label="d('connect_who')"
                    :hint="(x) => d('has_devices', { n: x.devices })"
                >
                    <div v-if="without.length > 1">
                        <Button kind="tonal" @click="chosen = new Set(without.map((x) => x.id))">
                            {{ d('connect_without') }}
                        </Button>
                    </div>
                </PeopleChoice>
            </PageSection>
            <PageSection :heading="d('hours')" :text="d('hours_hint')">
                <Select
                    v-model="hours"
                    hide-label
                    :label="d('hours')"
                    :options="[
                        { value: 1, label: d('hours_1') },
                        { value: 24, label: d('hours_24') },
                        { value: 72, label: d('hours_72') },
                        { value: 168, label: d('hours_168') },
                    ]"
                />
                <Banner v-if="problem" tone="error">{{ problem }}</Banner>
                <div class="c-form-actions">
                    <Button kind="filled" type="submit">{{ d('make', { n: chosen.size }) }}</Button>
                </div>
            </PageSection>
        </form>
    </AsyncView>
</template>

<style>
.c-sheet {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-32);
    outline: none;
}

.c-missed {
    padding-inline-start: 1.25rem;
}

.c-cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
    padding: 0;
    border-block-start: 1px solid var(--kds-color-outline-variant);
    border-inline-start: 1px solid var(--kds-color-outline-variant);
    list-style: none;
}

@media print {
    .c-cards {
        grid-template-columns: 1fr 1fr;
    }
}
</style>
