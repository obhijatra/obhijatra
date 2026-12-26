<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n';
import Avatar from '@/ui/Avatar.vue';
import ConsoleLayout from '@/ui/ConsoleLayout.vue';
import {
    iconBarChart,
    iconDescription,
    iconDevices,
    iconGroup,
    iconHome,
    iconMoreVert,
    iconSettings,
    iconTable,
} from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import Menu from '@/ui/Menu.vue';
import { page, say } from './page';

const items = computed(() =>
    [
        { to: 'home', label: say('Overview', 'সারসংক্ষেপ'), short: say('Overview', 'সারাংশ'), icon: iconHome },
        { to: 'forms', label: say('Forms', 'ফর্ম'), icon: iconDescription },
        {
            to: 'data',
            label: say('Data', 'ডেটা'),
            icon: iconTable,
            count: 15,
            countLabel: say('15 to review', '১৫টি যাচাই বাকি'),
        },
        {
            to: 'live',
            label: say('Live sessions', 'লাইভ সেশন'),
            short: say('Live', 'লাইভ'),
            icon: iconBarChart,
        },
        { to: 'people', label: say('People and roles', 'ব্যবহারকারী ও ভূমিকা'), icon: iconGroup },
        { to: 'devices', label: say('Devices', 'ডিভাইস'), icon: iconDevices },
        { to: 'settings', label: say('Settings', 'সেটিংস'), icon: iconSettings },
    ].map((i) => ({
        ...i,
        current: page.value === i.to || (i.to === 'data' && page.value.startsWith('record')),
    })),
);
</script>

<template>
    <ConsoleLayout
        :items="items"
        :product="common('product_name')"
        :site="say('Gaibandha field office', 'গাইবান্ধা মাঠ অফিস')"
    >
        <template #account>
            <div class="g-account">
                <Avatar name="Moushumi Das" />
                <div class="g-account-text">
                    <p class="ui-label">{{ say('Moushumi Das', 'মৌসুমী দাস') }}</p>
                    <p class="ui-caption ui-muted">{{ say('Administrator', 'অ্যাডমিন') }}</p>
                </div>
                <Menu
                    :items="[
                        { id: 'me', label: say('Your account', 'আপনার অ্যাকাউন্ট') },
                        { id: 'out', label: common('sign_out'), divider: true },
                    ]"
                >
                    <template #trigger="{ props }">
                        <IconButton
                            v-bind="props"
                            :icon="iconMoreVert"
                            :label="say('Account menu', 'অ্যাকাউন্ট মেনু')"
                        />
                    </template>
                </Menu>
            </div>
        </template>
        <slot />
    </ConsoleLayout>
</template>

<style>
.g-account {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    padding: var(--kds-space-4) var(--kds-space-4) 0 var(--kds-space-12);
}

.g-account-text {
    flex: 1;
    min-inline-size: 0;
}

@media (min-width: 52.5em) and (max-width: 74.99em) {
    .ui-console-side .g-account {
        flex-direction: column;
        padding: 0;
    }

    .ui-console-side .g-account-text {
        display: none;
    }
}
</style>
