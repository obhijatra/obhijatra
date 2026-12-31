<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { iconAdd } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import { useAsync } from '@/ui/use/async';
import { can } from '../../session';
import PeopleHead from './PeopleHead.vue';
import { roleAbout, roleName } from './roles';
import { p } from './words';

const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const own = computed(() => (roles.data?.roles ?? []).filter((r) => !r.builtin));
const ready = (scope: string) => (roles.data?.roles ?? []).filter((r) => r.builtin && r.scope === scope);
const groups = computed(() =>
    [
        { heading: p('roles_own'), text: p('roles_own_text'), roles: own.value },
        { heading: p('roles_project'), text: p('roles_project_text'), roles: ready('project') },
        { heading: p('roles_site'), text: p('roles_site_text'), roles: ready('site') },
    ].filter((g) => g.roles.length),
);
</script>

<template>
    <PeopleHead at="roles">
        <Button v-if="can('roles.manage')" kind="filled" :icon="iconAdd" to="/people/roles/new">
            {{ p('role_new') }}
        </Button>
    </PeopleHead>
    <AsyncView :of="roles" :lines="8">
        <div class="ui-stack-l">
            <section v-for="g in groups" :key="g.heading" class="ui-stack-s">
                <div>
                    <h2 class="ui-title">{{ g.heading }}</h2>
                    <p class="ui-muted">{{ g.text }}</p>
                </div>
                <ul class="ui-list">
                    <ListRow
                        v-for="r in g.roles"
                        :key="r.id"
                        :title="roleName(r)"
                        :note="roleAbout(r)"
                        :to="`/people/roles/${r.id}`"
                    />
                </ul>
            </section>
        </div>
    </AsyncView>
</template>
