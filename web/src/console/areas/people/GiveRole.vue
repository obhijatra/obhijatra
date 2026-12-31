<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import type { Person, RoleIn, RoleOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { useSubmit } from '../../form';
import type { Question } from './questions';
import RoleFields from './RoleFields.vue';
import { checkGift, detailFor, giftOut, newGift } from './roles';
import { p } from './words';

// Gives a person who is here already another role. Mounted while it is on screen.
const props = defineProps<{
    person: Person;
    roles: readonly RoleOut[];
    questions?: readonly Question[] | undefined;
    mayAddDetail?: boolean | undefined;
    attempt: Attempt;
    /** Sends the role, after adding to the person's details what its limit compares with. */
    give: (role: RoleIn, detail: Record<string, string> | null, attempt: Attempt) => Promise<unknown>;
}>();
const emit = defineEmits<{ close: [] }>();

const id = useId();
const open = ref(true);
watch(open, () => emit('close'));

const gift = ref(newGift());
const role = computed(() => props.roles.find((r) => r.id === gift.value.role));
const form = useSubmit(
    ['role', 'field', 'value', 'expires_at'],
    async (attempt) => {
        const out = giftOut(gift.value, role.value);
        const name = detailFor(gift.value.field);
        const missing = out.rows.kind === 'match' && props.person.properties[name] === undefined;
        await props.give(out, missing ? { [name]: gift.value.value.trim() } : null, attempt);
        open.value = false;
    },
    () => checkGift(gift.value, role.value),
    props.attempt,
);
</script>

<template>
    <Dialog v-model:open="open" :title="p('role_give_title', { name: person.name })" :firm="form.busy">
        <form :id="id" class="ui-stack" novalidate @submit.prevent="form.submit">
            <RoleFields
                v-model="gift"
                :roles="roles"
                :errors="form.errors"
                :details="person.properties"
                :may-add-detail="mayAddDetail"
                :questions="questions"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="form.busy" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" :form="id" :busy="form.busy">{{ p('role_give') }}</Button>
        </template>
    </Dialog>
</template>
