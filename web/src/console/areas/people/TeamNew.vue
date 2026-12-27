<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import { common, locale } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Combobox from '@/ui/Combobox.vue';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { useProject } from '../../project';
import { can as onSite, person as me } from '../../session';
import { checkLines, type Detail, fromLines, type PersonDraft } from './draft';
import PersonDetails from './PersonDetails.vue';
import { addDetails } from './person';
import PersonFields from './PersonFields.vue';
import { useQuestions } from './questions';
import RoleFields from './RoleFields.vue';
import { checkGift, detailFor, giftOut, newGift } from './roles';
import { p } from './words';

// Adds somebody to the team: a person who is new here, or one who has an account already.
const { project, can, at, above } = useProject();
const router = useRouter();

const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const choices = computed(() => (roles.data?.roles ?? []).filter((r) => r.scope === 'project'));
const questions = useQuestions(project.id, can('form.read'));

const seesAll = onSite('people.read');
const everybody = useAsync((signal) =>
    seesAll ? call('GET /api/v1/people', { signal }) : Promise.resolve<Person[]>([]),
);
const others = computed(() =>
    (everybody.data ?? []).filter(
        (x) => x.id !== me().id && x.status === 'active' && !x.roles.some((g) => g.project === project.id),
    ),
);

const who = ref<'new' | 'known'>('new');
const chosen = ref<string | null>(null);
const draft = ref<PersonDraft>({ name: '', email: '', language: locale.value });
const lines = ref<Detail[]>([]);
const gift = ref(newGift('collector'));
watch(who, () => form.clear());

const old = computed(() =>
    who.value === 'known' ? others.value.find((x) => x.id === chosen.value) : undefined,
);
const details = computed(() =>
    who.value === 'known' ? (old.value?.properties ?? {}) : fromLines(lines.value),
);
const role = computed(() => choices.value.find((r) => r.id === gift.value.role));
const mayAddDetail = computed(() => who.value === 'new' || onSite('people.manage'));

let done = false;
useUnsaved(() => !done && (draft.value.name.trim() !== '' || chosen.value !== null));

const form = useSubmit(
    ['name', 'email', 'person', 'details', 'role', 'field', 'value', 'expires_at'],
    async (attempt) => {
        const out = giftOut(gift.value, role.value);
        const name = detailFor(gift.value.field);
        const missing =
            out.rows.kind === 'match' && details.value[name] === undefined
                ? { [name]: gift.value.value.trim() }
                : undefined;
        let id = chosen.value ?? '';
        if (old.value) {
            if (missing) await addDetails(id, missing);
            await call('POST /api/v1/projects/{project}/team/{person}/roles', {
                path: { project: project.id, person: id },
                body: out,
                attempt,
            });
        } else {
            const made = await call('POST /api/v1/projects/{project}/team', {
                path: { project: project.id },
                body: { ...draft.value, properties: { ...details.value, ...missing }, roles: [out] },
                attempt,
            });
            id = made.id;
        }
        done = true;
        await router.replace(`${at('team', id)}?added`);
    },
    () => ({
        ...(who.value === 'new'
            ? {
                  name: draft.value.name.trim() ? undefined : p('name_empty'),
                  details: checkLines(lines.value),
              }
            : { person: chosen.value ? undefined : p('known_empty') }),
        ...checkGift(gift.value, role.value),
    }),
);
</script>

<template>
    <PageHeader
        :title="p('add')"
        :note="p('add_team_text', { project: project.name })"
        :above="above('team')"
    />
    <AsyncView :of="roles" :lines="8">
        <form class="c-form" novalidate :inert="form.busy" @submit.prevent="form.submit">
            <RadioGroup
                v-if="others.length"
                v-model="who"
                :label="p('who')"
                :options="[
                    { value: 'new', label: p('who_new') },
                    { value: 'known', label: p('who_known') },
                ]"
            />
            <PersonFields v-if="who === 'new'" v-model="draft" :errors="form.errors" />
            <Combobox
                v-else
                v-model="chosen"
                :label="p('person')"
                :options="others.map((x) => ({ value: x.id, label: x.name, hint: x.email }))"
                :error="form.errors['person']"
            />
            <hr class="c-line" />
            <RoleFields
                v-model="gift"
                :roles="choices"
                :errors="form.errors"
                :details="details"
                :may-add-detail="mayAddDetail"
                :questions="questions.data"
            />
            <template v-if="who === 'new'">
                <hr class="c-line" />
                <PersonDetails v-model="lines" :error="form.errors['details']" />
            </template>
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <Button kind="filled" type="submit" :busy="form.busy">{{ p('add_do') }}</Button>
                <Button kind="text" :to="at('team')">{{ common('cancel') }}</Button>
            </div>
        </form>
    </AsyncView>
</template>
