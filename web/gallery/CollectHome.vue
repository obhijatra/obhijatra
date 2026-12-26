<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { common } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import Banner from '@/ui/Banner.vue';
import BottomNav from '@/ui/BottomNav.vue';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconDescription,
    iconEditNote,
    iconLock,
    iconMoreHoriz,
    iconMoreVert,
    iconOutbox,
} from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Menu from '@/ui/Menu.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { say } from './page';

const sheet = ref(false);
const look = ref(false);
const items = computed(() => [
    { to: 'collect', label: say('Forms', 'ফর্ম'), icon: iconDescription, current: true },
    {
        to: 'drafts',
        label: say('Drafts', 'খসড়া'),
        icon: iconEditNote,
        current: false,
        count: 14,
        countLabel: say('14 drafts', '১৪টি খসড়া'),
    },
    {
        to: 'outbox',
        label: say('Outbox', 'আউটবক্স'),
        icon: iconOutbox,
        current: false,
        count: 3,
        countLabel: say('3 not sent', '৩টি পাঠানো হয়নি'),
    },
    {
        to: 'more',
        label: say('More', 'আরও'),
        icon: iconMoreHoriz,
        current: false,
        count: 2,
        countLabel: say('2 new messages', '২টি নতুন বার্তা'),
    },
]);
</script>

<template>
    <CollectLayout>
        <template #bar>
            <AppBar :title="say('Forms', 'ফর্ম')">
                <template #actions>
                    <IconButton :icon="iconLock" :label="say('Lock', 'লক করুন')" />
                    <Menu
                        :items="[{ id: 'look', label: say('Language and display', 'ভাষা ও চেহারা') }]"
                        @choose="look = true"
                    >
                        <template #trigger="{ props }">
                            <IconButton v-bind="props" :icon="iconMoreVert" :label="common('more_options')" />
                        </template>
                    </Menu>
                </template>
                <template #status>
                    <button type="button" class="g-sync ui-press" @click="sheet = true">
                        <StatusChip state="waiting">{{
                            say('3 waiting to send', '৩টি পাঠানোর অপেক্ষায়')
                        }}</StatusChip>
                        <span class="ui-caption ui-muted">{{
                            say('Last sent 09:15', 'শেষ পাঠানো ০৯:১৫')
                        }}</span>
                    </button>
                </template>
            </AppBar>
        </template>
        <div class="ui-stack-l">
            <Banner :heading="say('1 correction request', 'সংশোধনের ১টি অনুরোধ')" :icon="iconEditNote">
                {{
                    say(
                        'Farzana Yasmin asked you to check one answer.',
                        'ফারজানা ইয়াসমিন একটি উত্তর যাচাই করতে বলেছেন।',
                    )
                }}
                <template #actions
                    ><Button kind="text">{{ say('See the request', 'অনুরোধটি দেখুন') }}</Button></template
                >
            </Banner>
            <section>
                <h2 class="ui-title-s">{{ say('Continue', 'চালিয়ে যান') }}</h2>
                <ul class="ui-list">
                    <ListRow
                        to="question"
                        :icon="iconEditNote"
                        :title="say('Rahima Khatun’s household', 'রহিমা খাতুনের খানা')"
                        :note="
                            say('Household survey 2026 · draft from 10:42', 'খানা জরিপ ২০২৬ · ১০:৪২-এর খসড়া')
                        "
                    />
                </ul>
            </section>
            <section>
                <h2 class="ui-title-s">{{ say('Safe water project', 'নিরাপদ পানি প্রকল্প') }}</h2>
                <ul class="ui-list">
                    <ListRow
                        to="question"
                        :icon="iconDescription"
                        :title="say('Household survey 2026', 'খানা জরিপ ২০২৬')"
                        :note="say('Version 3 · 3 sections', 'সংস্করণ ৩ · ৩টি অংশ')"
                    />
                    <ListRow
                        to="question"
                        :icon="iconDescription"
                        :title="say('Follow-up visit', 'ফলো-আপ পরিদর্শন')"
                        :note="
                            say('Version 1 · 12 households assigned to you', 'সংস্করণ ১ · আপনার জন্য ১২টি খানা')
                        "
                    />
                    <ListRow
                        to="question"
                        :icon="iconDescription"
                        :title="say('Water point inspection', 'পানির উৎস পরিদর্শন')"
                        :note="say('Version 2 · updated today', 'সংস্করণ ২ · আজ হালনাগাদ')"
                    />
                </ul>
            </section>
        </div>
        <template #foot><BottomNav :label="common('main_navigation')" :items="items" /></template>
    </CollectLayout>
    <BottomSheet v-model:open="sheet" :title="say('Sending', 'পাঠানো')">
        <p>
            {{
                say(
                    '3 forms wait on this phone. They are sent when the internet is stable; until then they are safe here.',
                    'এই ফোনে ৩টি ফর্ম অপেক্ষায় আছে। ইন্টারনেট স্থির হলে পাঠানো হবে; তার আগে এগুলো এখানে নিরাপদ।',
                )
            }}
        </p>
        <ProgressBar
            :label="say('Photos', 'ছবি')"
            :value="12"
            :max="30"
            :amount="say('12 of 30 MB', '৩০ MB-র ১২ MB')"
        />
        <template #actions>
            <Button @click="sheet = false">{{ say('Pause sending', 'পাঠানো থামান') }}</Button>
            <Button kind="filled">{{ common('send_now') }}</Button>
        </template>
    </BottomSheet>
    <BottomSheet v-model:open="look" :title="say('Language and display', 'ভাষা ও চেহারা')"
        ><AppearanceSettings
    /></BottomSheet>
</template>

<style>
.g-sync {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-12);
    inline-size: 100%;
    min-block-size: 48px;
    padding-inline: var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-s);
}
</style>
