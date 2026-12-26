<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { LinkOut, Person } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import { iconLink } from '@/ui/icons/icons';
import PasswordLink from '../../parts/PasswordLink.vue';
import { p } from './words';

// Whether somebody can sign in to this website, and a link for their password.
const props = defineProps<{
    person: Person;
    may: boolean;
    /** The project in whose team this is, or nothing on the pages for the whole site. */
    project?: string | undefined;
}>();
const linking = ref(false);
const text = computed(() => {
    const { name, email, can_sign_in, last_login_at } = props.person;
    if (!email) return p('login_no_email', { name });
    if (!can_sign_in) return p('login_not_yet', { name });
    return last_login_at ? p('login_last', { when: formatRelative(last_login_at) }) : p('login_never');
});

const make = (): Promise<LinkOut> =>
    props.project === undefined
        ? call('POST /api/v1/people/{person}/link', { path: { person: props.person.id } })
        : call('POST /api/v1/projects/{project}/team/{person}/link', {
              path: { project: props.project, person: props.person.id },
          });
</script>

<template>
    <p>{{ text }}</p>
    <div v-if="may && person.email && person.status === 'active'">
        <Button :icon="iconLink" @click="linking = true">
            {{ p(person.can_sign_in ? 'link_new' : 'link_make') }}
        </Button>
    </div>
    <PasswordLink v-if="linking" :name="person.name" :make="make" @close="linking = false" />
</template>
