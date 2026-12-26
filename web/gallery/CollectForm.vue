<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { common } from '@/lib/i18n';
import ActionBar from '@/ui/ActionBar.vue';
import AppBar from '@/ui/AppBar.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconArrowBack, iconArrowForward, iconMoreVert } from '@/ui/icons/icons';
import ProgressBar from '@/ui/ProgressBar.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import TextField from '@/ui/TextField.vue';
import { say } from './page';

const water = ref<string | undefined>('tube');
const people = ref('৩৩');
</script>

<template>
    <CollectLayout>
        <template #bar>
            <AppBar
                :title="say('Household survey 2026', 'খানা জরিপ ২০২৬')"
                :note="say('Rahima Khatun’s household', 'রহিমা খাতুনের খানা')"
                leave="close"
                :leave-label="say('Save and close', 'সংরক্ষণ করে বন্ধ করুন')"
                leave-to="collect"
            >
                <template #actions
                    ><IconButton :icon="iconMoreVert" :label="common('more_options')"
                /></template>
            </AppBar>
        </template>
        <div class="ui-stack-l">
            <ProgressBar :label="say('Section 1 of 3', 'অংশ ১/৩')" :value="2" :max="14" hide-label />
            <RadioGroup
                v-model="water"
                rows
                required
                :label="say('What is the main source of drinking water?', 'খাবার পানির প্রধান উৎস কোনটি?')"
                :hint="
                    say(
                        'Where does most of this household’s drinking water come from? Choose one.',
                        'এই খানার বেশির ভাগ খাবার পানি কোথা থেকে আসে? একটি বেছে নিন।',
                    )
                "
                :options="[
                    { value: 'tube', label: say('Tube well', 'নলকূপ') },
                    { value: 'deep', label: say('Deep tube well', 'গভীর নলকূপ') },
                    { value: 'pipe', label: say('Piped water (tap)', 'পাইপের পানি (ট্যাপ)') },
                    { value: 'pond', label: say('Pond or river', 'পুকুর বা নদী') },
                    { value: 'rain', label: say('Rainwater', 'বৃষ্টির পানি') },
                ]"
            />
            <TextField
                v-model="people"
                width="xs"
                inputmode="numeric"
                required
                :label="say('How many people usually live here?', 'এখানে সাধারণত কতজন থাকেন?')"
                :error="say('Enter a number from 1 to 30.', '১ থেকে ৩০-এর মধ্যে একটি সংখ্যা লিখুন।')"
            />
        </div>
        <template #foot>
            <ActionBar>
                <Button :icon="iconArrowBack">{{ common('previous') }}</Button>
                <Button kind="filled" :trailing="iconArrowForward">{{ common('next') }}</Button>
            </ActionBar>
        </template>
    </CollectLayout>
</template>
