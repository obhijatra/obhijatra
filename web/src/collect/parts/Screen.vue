<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import BottomNav from '@/ui/BottomNav.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconDescription, iconEditNote, iconLock, iconMoreHoriz, iconOutbox } from '@/ui/icons/icons';
import type { NavItem } from '@/ui/nav';
import { lockNow, sync } from '../state/app';
import { unread } from '../state/news';
import { t } from '../words';
import SyncLine from './SyncLine.vue';

// The frame of every page of somebody who has unlocked the app. The four main pages show how sending
// goes, a lock, and the navigation; the pages below them an arrow back.
const props = defineProps<{
    title: string;
    note?: string | undefined;
    /** Which of the four main pages this is. */
    main?: '/' | '/drafts' | '/outbox' | '/more' | undefined;
    /** Where the arrow goes. */
    back?: string | undefined;
}>();

const items = computed((): NavItem[] => {
    const { unsent = 0, drafts = 0 } = sync.value ?? {};
    const at = (to: NonNullable<typeof props.main>) => ({ to, current: props.main === to });
    return [
        { ...at('/'), label: t('forms'), icon: iconDescription },
        {
            ...at('/drafts'),
            label: t('drafts'),
            icon: iconEditNote,
            count: drafts,
            countLabel: t('drafts_count', { n: drafts }),
        },
        {
            ...at('/outbox'),
            label: t('outbox'),
            icon: iconOutbox,
            count: unsent,
            countLabel: t('unsent_count', { n: unsent }),
        },
        {
            ...at('/more'),
            label: t('more'),
            icon: iconMoreHoriz,
            count: unread.value,
            countLabel: t('unread_count', { n: unread.value }),
        },
    ];
});
</script>

<template>
    <CollectLayout>
        <template #bar>
            <AppBar
                :title="title"
                :note="note"
                :leave="back === undefined ? undefined : 'back'"
                :leave-to="back"
            >
                <template v-if="main || $slots.actions" #actions>
                    <slot name="actions" />
                    <IconButton v-if="main" :icon="iconLock" :label="t('lock_now')" @click="lockNow" />
                </template>
                <template v-if="main || $slots.status" #status>
                    <slot name="status"><SyncLine /></slot>
                </template>
            </AppBar>
        </template>
        <div class="a-page"><slot /></div>
        <template #foot>
            <slot name="foot"
                ><BottomNav v-if="main" :label="common('main_navigation')" :items="items"
            /></slot>
        </template>
    </CollectLayout>
</template>
