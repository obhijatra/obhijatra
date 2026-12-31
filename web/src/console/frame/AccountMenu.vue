<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { common, errorText } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Avatar from '@/ui/Avatar.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconKey, iconLogout, iconMoreVert, iconPerson } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import { confirm } from '@/ui/dialogs';
import { person, signOut } from '../session';
import { t } from '../words';

// The signed-in person, at the foot of the navigation.
const who = computed(person);
const leaving = ref(false);

async function choose(id: string) {
    if (id !== 'out' || leaving.value) return;
    leaving.value = true;
    try {
        await signOut();
    } catch (e) {
        leaving.value = false;
        await confirm({
            title: t('sign_out_failed'),
            text: errorText(e),
            confirm: common('try_again'),
            work: signOut,
        });
    }
}
</script>

<template>
    <div class="c-account">
        <Avatar :name="who.name" />
        <div class="c-account-text">
            <Anchor to="/account" class="c-account-name">{{ who.name }}</Anchor>
            <p class="ui-caption ui-muted">{{ who.email }}</p>
        </div>
        <Menu
            :items="[
                { id: 'account', label: t('account'), icon: iconPerson, to: '/account' },
                { id: 'keys', label: t('keys'), icon: iconKey, to: '/keys' },
                { id: 'out', label: common('sign_out'), icon: iconLogout },
            ]"
            @choose="choose"
        >
            <template #trigger="{ props }">
                <IconButton v-bind="props" :icon="iconMoreVert" :label="t('account_menu')" />
            </template>
        </Menu>
    </div>
</template>

<style>
/* With very large text the button goes below the name, which keeps whole words. */
.c-account {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-12);
    padding: var(--kds-space-4) var(--kds-space-4) 0 var(--kds-space-12);
}

.c-account-text {
    flex: 1 1 5rem;
    min-inline-size: 0;
}

.c-account > :last-child {
    margin-inline-start: auto;
}

.c-account-name {
    color: inherit;
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-type-label-weight);
    line-height: var(--kds-type-label-line);
    text-decoration: none;
}

.c-account-text > p {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

@media (hover: hover) {
    .c-account-name:hover {
        text-decoration: underline;
    }
}

@media (min-width: 52.5em) and (max-width: 74.99em) {
    .ui-console-side .c-account {
        flex-direction: column;
        padding: 0;
    }

    .ui-console-side .c-account-text {
        display: none;
    }
}
</style>
