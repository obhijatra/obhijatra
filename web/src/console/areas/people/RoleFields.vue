<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, watch } from 'vue';
import type { RoleOut } from '@/lib/api/types.gen';
import DateField from '@/ui/DateField.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { today, toIso } from '@/ui/use/dates';
import type { Question } from './questions';
import { detailFor, type Gift, roleAbout, roleName, showsRecords } from './roles';
import { p } from './words';

// A role, the records it covers and its last day. Used when a person is added and later.
const props = defineProps<{
    /** The roles that can be chosen here: those for the site, or those for a project. */
    roles: readonly RoleOut[];
    errors: Readonly<Record<string, string | undefined>>;
    /** What is known about the person; a limit to some records compares the answers with it. */
    details: Readonly<Record<string, string>>;
    /** Whether what the limit needs may be added to the details here. */
    mayAddDetail?: boolean | undefined;
    questions?: readonly Question[] | undefined;
    /** Leaves "no role" as a choice. */
    optional?: boolean | undefined;
}>();
const gift = defineModel<Gift>({ required: true });

const role = computed(() => props.roles.find((r) => r.id === gift.value.role));
const known = computed(() => props.details[detailFor(gift.value.field)]);
watch(known, (value) => {
    if (value !== undefined) gift.value.value = value;
});
const list = 'c-questions';
</script>

<template>
    <div class="ui-stack-l">
        <div class="ui-stack-s">
            <Select
                v-model="gift.role"
                :label="p('role')"
                :optional="optional"
                :placeholder="optional ? undefined : p('role_choose_one')"
                :options="[
                    ...(optional ? [{ value: null, label: p('role_none') }] : []),
                    ...roles.map((r) => ({ value: r.id, label: roleName(r) })),
                ]"
                :error="errors['role']"
            />
            <p v-if="role" class="ui-muted" role="status">{{ roleAbout(role) }}</p>
        </div>
        <template v-if="showsRecords(role) && role?.scope === 'project'">
            <RadioGroup
                v-model="gift.rows"
                :label="p('rows')"
                :hint="p('rows_hint')"
                :options="[
                    { value: 'all', label: p('rows_all') },
                    { value: 'own', label: p('rows_own') },
                    { value: 'match', label: p('rows_match'), hint: p('rows_match_hint') },
                ]"
            />
            <div v-if="gift.rows === 'match'" class="c-inset ui-stack">
                <TextField
                    v-model="gift.field"
                    width="m"
                    autocapitalize="off"
                    autocomplete="off"
                    spellcheck="false"
                    :list="list"
                    :label="p('rows_field')"
                    :hint="p('rows_field_hint')"
                    :error="errors['field']"
                />
                <datalist :id="list">
                    <option v-for="q in questions ?? []" :key="q.path" :value="q.path">{{ q.label }}</option>
                </datalist>
                <TextField
                    v-model="gift.value"
                    width="m"
                    autocapitalize="off"
                    autocomplete="off"
                    spellcheck="false"
                    :readonly="known !== undefined || !mayAddDetail"
                    :label="p('rows_value')"
                    :hint="
                        p(
                            known !== undefined
                                ? 'rows_value_known'
                                : mayAddDetail
                                  ? 'rows_value_hint'
                                  : 'rows_value_missing',
                        )
                    "
                    :error="errors['value']"
                />
            </div>
        </template>
        <DateField
            v-if="gift.role"
            v-model="gift.until"
            optional
            :min="toIso(today())"
            :label="p('until_label')"
            :hint="p('until_hint')"
            :error="errors['expires_at']"
        />
    </div>
</template>

<style>
.c-inset {
    padding-inline-start: var(--kds-space-16);
    border-inline-start: 2px solid var(--kds-color-outline-variant);
}
</style>
