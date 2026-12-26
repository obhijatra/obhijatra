<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { PersonRole, RoleOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import ListRow from '@/ui/ListRow.vue';
import { roleAbout, roleName, rowsText, showsRecords, untilText } from './roles';
import { p } from './words';

// The roles a person holds, each with what it covers and until when.
const props = defineProps<{
    grants: readonly PersonRole[];
    roles: readonly RoleOut[];
    details: Record<string, string>;
    /** Whether roles can be taken away here. */
    may?: boolean | undefined;
}>();
defineEmits<{ take: [grant: PersonRole] }>();

const role = (g: PersonRole) => props.roles.find((r) => r.id === g.role);
</script>

<template>
    <ul class="ui-list">
        <ListRow v-for="g in grants" :key="g.id" :title="roleName(role(g))">
            <template #note>
                <span class="c-grant">
                    <span>{{ roleAbout(role(g)) }}</span>
                    <span v-if="g.project && showsRecords(role(g))">{{ rowsText(g, details) }}</span>
                    <span v-if="g.expires_at">{{ untilText(g) }}</span>
                </span>
            </template>
            <template v-if="may" #end>
                <Button
                    kind="text"
                    :aria-label="p('role_take', { role: roleName(role(g)) })"
                    @click="$emit('take', g)"
                >
                    {{ common('remove') }}
                </Button>
            </template>
        </ListRow>
    </ul>
</template>

<style>
.c-grant {
    display: flex;
    flex-direction: column;
}
</style>
