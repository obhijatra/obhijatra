<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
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
/** The person cannot sign in any more until they have chosen another password. */
const emit = defineEmits<{ ended: [] }>();
const linking = ref(false);
const text = computed(() => {
    const { name, email, can_sign_in, password_ended, last_login_at } = props.person;
    if (!email) return p('login_no_email', { name });
    if (!can_sign_in) return p(password_ended ? 'login_ended' : 'login_not_yet', { name });
    return last_login_at ? p('login_last', { when: formatRelative(last_login_at) }) : p('login_never');
});

const path = { person: props.person.id };
const inProject = { ...path, project: props.project ?? '' };
function make(end_old: boolean) {
    const body = { end_old };
    return props.project === undefined
        ? call('POST /api/v1/people/{person}/link', { path, body })
        : call('POST /api/v1/projects/{project}/team/{person}/link', { path: inProject, body });
}
function mail(token: string, attempt: Attempt) {
    const body = { token };
    return props.project === undefined
        ? call('POST /api/v1/people/{person}/link/mail', { path, body, attempt })
        : call('POST /api/v1/projects/{project}/team/{person}/link/mail', { path: inProject, body, attempt });
}
</script>

<template>
    <p>{{ text }}</p>
    <div v-if="may && person.email && person.status === 'active'">
        <Button :icon="iconLink" @click="linking = true">
            {{ p(person.can_sign_in || person.password_ended ? 'link_new' : 'link_make') }}
        </Button>
    </div>
    <PasswordLink
        v-if="linking"
        :person="person"
        :make="make"
        :mail="mail"
        @ended="emit('ended')"
        @close="linking = false"
    />
</template>
