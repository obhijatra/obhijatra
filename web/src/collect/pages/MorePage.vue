<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { ListItem } from '@/device';
import ListRow from '@/ui/ListRow.vue';
import Badge from '@/ui/Badge.vue';
import {
    iconGroupAdd,
    iconHistory,
    iconInfo,
    iconLock,
    iconLogout,
    iconMail,
    iconSettings,
    iconTable,
} from '@/ui/icons/icons';
import Screen from '../parts/Screen.vue';
import { lockNow, people, person } from '../state/app';
import { earlier } from '../state/earlier';
import { useLive } from '../state/live';
import { unread } from '../state/news';
import { t } from '../words';

const page = useLive(['forms', 'rows'], async ({ library }) => ({
    lists: (await library.all<ListItem>('list')).length,
}));
const others = computed(() => people.value.length > 1);
</script>

<template>
    <Screen :title="t('more')" main="/more">
        <p class="a-intro">
            {{ t('more_intro', { name: person?.name ?? '', site: person?.siteName ?? '' }) }}
        </p>
        <ul class="ui-list">
            <ListRow to="/messages" :icon="iconMail" :title="t('messages')" :note="t('messages_note')">
                <template v-if="unread" #end>
                    <Badge :count="unread" :label="t('unread_count', { n: unread })" />
                </template>
            </ListRow>
            <ListRow
                v-if="page.data?.lists"
                to="/lists"
                :icon="iconTable"
                :title="t('lists')"
                :note="t('lists_note')"
            />
            <ListRow
                v-if="earlier.length"
                to="/earlier"
                :icon="iconHistory"
                :title="t('earlier')"
                :note="t('earlier_note')"
            />
            <ListRow to="/settings" :icon="iconSettings" :title="t('settings')" :note="t('settings_note')" />
            <ListRow to="/about" :icon="iconInfo" :title="t('about')" :note="t('about_note')" />
        </ul>
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('this_device') }}</h2>
            <ul class="ui-list">
                <ListRow
                    button
                    :icon="iconLock"
                    :title="t(others ? 'lock_or_change' : 'lock_now')"
                    :note="t(others ? 'lock_or_change_note' : 'lock_note')"
                    @press="lockNow"
                />
                <ListRow
                    to="/join"
                    :icon="iconGroupAdd"
                    :title="t('add_person')"
                    :note="t('add_person_note')"
                />
                <ListRow to="/leave" :icon="iconLogout" :title="t('leave')" :note="t('leave_note')" />
            </ul>
        </section>
    </Screen>
</template>
