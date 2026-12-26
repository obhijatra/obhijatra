<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { common, formatDateTime } from '@/lib/i18n';
import ActionRow from './Answers.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconCheckCircle, iconChevronLeft, iconChevronRight, iconFlag } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import StatusChip from '@/ui/StatusChip.vue';
import TextArea from '@/ui/TextArea.vue';
import Frame from './Frame.vue';
import { say } from './page';

const comment = ref('');
const at = new Date(2026, 11, 16, 11, 41).getTime();
</script>

<template>
    <Frame>
        <PageHeader
            title="HH-0104"
            :above="[
                { label: say('Household survey 2026', 'খানা জরিপ ২০২৬'), to: 'data' },
                { label: say('Records', 'রেকর্ড'), to: 'data' },
            ]"
        >
            <template #note
                >{{ say('Collected by Jahid Hasan on Phone 07, received ', 'জাহিদ হাসান, ফোন ০৭ · পৌঁছেছে ')
                }}{{ formatDateTime(at) }}</template
            >
            <template #actions>
                <StatusChip state="has_issues" filled />
                <IconButton :icon="iconChevronLeft" :label="say('Previous record', 'আগের রেকর্ড')" />
                <IconButton :icon="iconChevronRight" :label="say('Next record', 'পরের রেকর্ড')" />
            </template>
        </PageHeader>
        <div class="g-record">
            <div class="ui-stack-l">
                <ActionRow
                    :heading="say('Household', 'খানা')"
                    :answers="[
                        [say('Name of the household head', 'খানা প্রধানের নাম'), 'শফিকুল ইসলাম'],
                        [say('Union', 'ইউনিয়ন'), 'Boali'],
                        [
                            say('How many people live in this household?', 'এই খানায় কতজন মানুষ থাকেন?'),
                            say('6 (was 7)', '৬ (আগে ৭)'),
                        ],
                        [
                            say('Main source of drinking water', 'খাবার পানির প্রধান উৎস'),
                            say('Tube well', 'নলকূপ'),
                        ],
                        [
                            say(
                                'Does the household use a sanitary latrine?',
                                'খানাটি কি স্বাস্থ্যসম্মত পায়খানা ব্যবহার করে?',
                            ),
                            common('yes'),
                        ],
                    ]"
                />
                <ActionRow
                    :heading="say('Location', 'অবস্থান')"
                    :answers="[
                        [say('Position', 'স্থানাঙ্ক'), '25.3291, 89.5281'],
                        [say('Accuracy', 'নির্ভুলতা'), say('6 m', '৬ মিটার')],
                    ]"
                />
            </div>
            <aside class="ui-stack g-review">
                <h2 class="ui-title-s">{{ say('Review', 'যাচাই') }}</h2>
                <div>
                    <p class="ui-label">Arif Hossain</p>
                    <p>
                        {{
                            say(
                                'Members says 7, but the roster lists only 6 names. Please check.',
                                'সদস্য ৭ লেখা, কিন্তু তালিকায় নাম আছে ৬ জনের। দেখে জানান।',
                            )
                        }}
                    </p>
                </div>
                <TextArea v-model="comment" :label="say('Add a comment', 'মন্তব্য লিখুন')" :rows="2" />
                <div class="ui-cluster">
                    <Button kind="filled" :icon="iconCheckCircle">{{ say('Approve', 'অনুমোদন করুন') }}</Button>
                    <Button :icon="iconFlag">{{ say('Send back', 'ফেরত পাঠান') }}</Button>
                </div>
                <Banner>{{
                    say(
                        'The corrected record goes to the collector’s phone at its next sync.',
                        'পরের সিঙ্কে ঠিক করা রেকর্ডটি সংগ্রহকারীর ফোনে যাবে।',
                    )
                }}</Banner>
            </aside>
        </div>
    </Frame>
</template>

<style>
.g-record {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 22rem;
    gap: var(--kds-space-48);
    align-items: start;
}

@media (max-width: 74.99em) {
    .g-record {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
