<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue';
import { ApiError } from '@/lib/api/client';
import { common, formatBytes, formatDate, formatList, formatNumber, formatRelative } from '@/lib/i18n';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Avatar from '@/ui/Avatar.vue';
import Badge from '@/ui/Badge.vue';
import Banner from '@/ui/Banner.vue';
import BottomSheet from '@/ui/BottomSheet.vue';
import Breadcrumbs from '@/ui/Breadcrumbs.vue';
import Button from '@/ui/Button.vue';
import Card from '@/ui/Card.vue';
import BarChart from '@/ui/charts/BarChart.vue';
import ColumnChart from '@/ui/charts/ColumnChart.vue';
import Histogram from '@/ui/charts/Histogram.vue';
import LineChart from '@/ui/charts/LineChart.vue';
import { bins } from '@/ui/charts/scale';
import StackedBarChart from '@/ui/charts/StackedBarChart.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Chip from '@/ui/Chip.vue';
import CodeText from '@/ui/CodeText.vue';
import Combobox from '@/ui/Combobox.vue';
import DataTable from '@/ui/DataTable.vue';
import DateField from '@/ui/DateField.vue';
import Dialog from '@/ui/Dialog.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import ErrorSummary from '@/ui/ErrorSummary.vue';
import FileDrop from '@/ui/FileDrop.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import * as icons from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Menu from '@/ui/Menu.vue';
import PasswordField from '@/ui/PasswordField.vue';
import Phrase from '@/ui/Phrase.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import QrCode from '@/ui/QrCode.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import SearchField from '@/ui/SearchField.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import Skeleton from '@/ui/Skeleton.vue';
import { showSnack } from '@/ui/snackbar';
import { STATES, type RecordState } from '@/ui/states';
import StatusChip from '@/ui/StatusChip.vue';
import Switch from '@/ui/Switch.vue';
import Tabs from '@/ui/Tabs.vue';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import Tooltip from '@/ui/Tooltip.vue';
import { useAsync } from '@/ui/use/async';
import { say } from './page';
import { record, villages } from './sample';

const name = ref('');
const text = ref(say('The tube well is shared by four households.', 'নলকূপটি চারটি খানা মিলে ব্যবহার করে।'));
const password = ref('');
const role = ref<string | undefined>();
const village = ref<number | null>(4);
const person = ref<string | null>(null);
const agree = ref(true);
const some = ref(false);
const wifi = ref(true);
const often = ref<string | undefined>('day');
const view = ref('table');
const day = ref<string | null>('2026-12-26');
const search = ref('');
const chip = ref(true);
const tab = ref<'waiting' | 'sent'>('waiting');
const dialog = ref(false);
const sheet = ref(false);
const files = ref<string[]>([]);
const columns = ref({ union: true, by: false });
const problems = useTemplateRef<{ focus(): void }>('problems');
const allIcons = Object.entries(icons);
const failing = useAsync<string>(() => Promise.reject(new ApiError(0, 'no_connection')));
const now = ref(0);
onMounted(() => (now.value = Date.now()));

const findPerson = async (query: string) => {
    await new Promise((r) => setTimeout(r, 300));
    return ['Nasrin Akter', 'Jahid Hasan', 'Rina Akter', 'Habibur Rahman', 'মৌসুমী দাস']
        .filter((n) => n.toLowerCase().includes(query.toLowerCase()))
        .map((label) => ({ value: label, label, hint: say('Collector, Gaibandha', 'সংগ্রহকারী, গাইবান্ধা') }));
};
const ask = () =>
    confirm({
        title: say('Delete this project?', 'প্রকল্পটি মুছবেন?'),
        text: say(
            'Its 4 forms and 1,240 records are deleted with it. This cannot be undone.',
            'এর ৪টি ফর্ম ও ১,২৪০টি রেকর্ডও মুছে যাবে। এটি আর ফেরানো যাবে না।',
        ),
        type: say('Safe water', 'নিরাপদ পানি'),
        confirm: common('delete'),
        danger: true,
    });
const ages = Array.from({ length: 400 }, (_, i) =>
    Math.round(18 + ((i * 37) % 23) + ((i * 17) % 29) + ((i * 7) % 13)),
);
</script>

<template>
    <main class="g-page">
        <header>
            <h1>{{ say('Components', 'উপাদান') }}</h1>
            <p class="ui-muted ui-prose">
                {{
                    say(
                        'Everything the website is made of, in the state people meet it.',
                        'ওয়েবসাইট যা যা দিয়ে তৈরি, যেমন অবস্থায় মানুষ তা দেখেন।',
                    )
                }}
            </p>
        </header>

        <section id="appearance">
            <h2>{{ say('Appearance', 'চেহারা') }}</h2>
            <div class="g-narrow"><AppearanceSettings /></div>
        </section>

        <section id="type">
            <h2>{{ say('Type', 'লেখা') }}</h2>
            <div class="ui-stack-s">
                <p class="ui-display">{{ formatNumber(1234567) }}</p>
                <p class="ui-headline-l">{{ say('Water point inspection', 'পানির উৎস পরিদর্শন') }}</p>
                <p class="ui-headline-s">ক্ষ জ্ঞ ঞ্চ ঙ্গ ষ্ণ হ্ম ন্ত্র স্ত্র ক্ষ্ম র‍্যাব উৎসব</p>
                <p class="ui-title">{{ say('How many people live here?', 'এই খানায় কতজন মানুষ থাকেন?') }}</p>
                <p class="ui-body-l">গ্রীষ্মকালে নলকূপের পানির স্তর নিচে নেমে যায়, তাই ক্ষুদ্র কৃষকেরা কষ্টে পড়েন।</p>
                <p>
                    দুর্গম চরাঞ্চলে বিশুদ্ধ পানির সঙ্কট; প্রত্যন্ত অঞ্চলের স্বাস্থ্যকর্মীরা সপ্তাহে দুইদিন আসেন। Mixed with
                    English: HH-0104.
                </p>
                <p class="ui-caption ui-muted">
                    {{ formatDate(new Date(2026, 11, 26)) }} · {{ formatBytes(12_300_000) }} ·
                    {{ formatRelative(now - 180_000, now) }} ·
                    {{ formatList([say('forms', 'ফর্ম'), say('data', 'ডেটা'), say('people', 'মানুষ')]) }}
                </p>
                <p>
                    <Phrase
                        :of="[
                            say('By going on you accept the ', 'চালিয়ে গেলে আপনি '),
                            { name: 'rules' },
                            say('.', ' মেনে নিচ্ছেন।'),
                        ]"
                        ><template #rules
                            ><a href="#rules">{{ say('rules of use', 'ব্যবহারের নিয়ম') }}</a></template
                        ></Phrase
                    >
                </p>
            </div>
        </section>

        <section id="buttons">
            <h2>{{ say('Buttons', 'বোতাম') }}</h2>
            <div class="ui-cluster">
                <Button kind="filled">{{ say('Publish form', 'ফর্ম প্রকাশ করুন') }}</Button>
                <Button kind="tonal" :icon="icons.iconAdd">{{ say('New project', 'নতুন প্রকল্প') }}</Button>
                <Button :icon="icons.iconDownload">{{ common('download') }}</Button>
                <Button kind="text">{{ common('cancel') }}</Button>
                <Button kind="danger">{{ common('delete') }}</Button>
                <Button kind="danger-text" :icon="icons.iconDelete">{{ common('delete') }}</Button>
            </div>
            <div class="ui-cluster">
                <Button kind="filled" busy>{{ common('save') }}</Button>
                <Button busy>{{ common('save') }}</Button>
                <Button kind="filled" disabled>{{ common('save') }}</Button>
                <Button disabled>{{ common('save') }}</Button>
                <Button kind="tonal" to="data" :trailing="icons.iconArrowForward">{{
                    common('continue')
                }}</Button>
            </div>
            <div class="ui-cluster">
                <IconButton :icon="icons.iconEdit" :label="common('edit')" />
                <IconButton
                    :icon="icons.iconStar"
                    :label="say('Keep at the top', 'উপরে রাখুন')"
                    :pressed="chip"
                    @click="chip = !chip"
                />
                <IconButton kind="tonal" :icon="icons.iconAdd" :label="common('add')" />
                <IconButton kind="filled" :icon="icons.iconSend" :label="common('send_now')" />
                <IconButton kind="outlined" :icon="icons.iconPrint" :label="common('print')" />
                <IconButton :icon="icons.iconNotifications" :label="say('Messages', 'বার্তা')" :badge="3" />
                <IconButton small :icon="icons.iconMoreHoriz" :label="common('more_options')" />
                <Tooltip :text="say('Sent to every phone at its next sync', 'পরের সিঙ্কে সব ফোনে যাবে')">
                    <Button kind="text">{{ say('With a tooltip', 'টুলটিপসহ') }}</Button>
                </Tooltip>
            </div>
        </section>

        <section id="fields">
            <h2>{{ say('Fields', 'তথ্যের ঘর') }}</h2>
            <div class="g-fields">
                <TextField
                    v-model="name"
                    :label="say('Project name', 'প্রকল্পের নাম')"
                    required
                    :hint="say('People see this name on their phones.', 'সবাই ফোনে এই নাম দেখবেন।')"
                />
                <TextField
                    id="email"
                    model-value="nasrin@example"
                    type="email"
                    :label="say('E-mail address', 'ই-মেইল ঠিকানা')"
                    :error="say('This is not a complete e-mail address.', 'ই-মেইল ঠিকানাটি সম্পূর্ণ নয়।')"
                />
                <TextField
                    model-value="1,250"
                    :label="say('Daily allowance', 'দৈনিক ভাতা')"
                    prefix="BDT"
                    suffix="/ day"
                    inputmode="decimal"
                    width="s"
                    optional
                />
                <TextField model-value="HH-0104" :label="say('Record number', 'রেকর্ড নম্বর')" code disabled />
                <PasswordField
                    v-model="password"
                    :label="say('New password', 'নতুন পাসওয়ার্ড')"
                    autocomplete="new-password"
                />
                <Select
                    v-model="role"
                    :label="say('Role', 'ভূমিকা')"
                    :placeholder="say('Choose a role', 'একটি ভূমিকা বাছুন')"
                    :options="[
                        { value: 'collector', label: say('Collector', 'সংগ্রহকারী') },
                        { value: 'supervisor', label: say('Supervisor', 'তত্ত্বাবধায়ক') },
                        { value: 'analyst', label: say('Analyst', 'বিশ্লেষক') },
                    ]"
                />
                <Combobox
                    v-model="village"
                    :options="villages"
                    :label="say('Village (10,000 choices)', 'গ্রাম (১০,০০০টি)')"
                    clearable
                />
                <Combobox
                    v-model="person"
                    :options="findPerson"
                    :label="say('Person', 'ব্যক্তি')"
                    :placeholder="say('Type a name', 'নাম লিখুন')"
                />
                <DateField
                    v-model="day"
                    :label="say('Day of the visit', 'পরিদর্শনের দিন')"
                    min="2026-01-01"
                    max="2027-12-31"
                />
                <div class="g-end">
                    <SearchField v-model="search" :label="say('Search forms', 'ফর্ম খুঁজুন')" />
                </div>
                <TextArea v-model="text" :label="say('Comment', 'মন্তব্য')" :limit="50" />
                <FileDrop
                    :label="say('Form file', 'ফর্মের ফাইল')"
                    :hint="say('An XLSForm (.xlsx), up to 25 MB', 'XLSForm (.xlsx), সর্বোচ্চ ২৫ MB')"
                    accept=".xlsx"
                    :max-bytes="25_000_000"
                    :error="files[0]"
                    @files="files = $event.map((f) => f.name)"
                />
            </div>
        </section>

        <section id="choices">
            <h2>{{ say('Choices', 'বাছাই') }}</h2>
            <div class="g-fields">
                <div>
                    <Checkbox
                        v-model="agree"
                        :label="
                            say(
                                'Collectors may correct their own records',
                                'সংগ্রহকারী নিজের রেকর্ড ঠিক করতে পারবেন',
                            )
                        "
                        :hint="
                            say('Until a supervisor has approved them', 'তত্ত্বাবধায়ক অনুমোদন করার আগে পর্যন্ত')
                        "
                    />
                    <Checkbox v-model="some" some :label="say('All unions', 'সব ইউনিয়ন')" />
                    <Checkbox
                        :model-value="false"
                        disabled
                        :label="say('Not available for this form', 'এই ফর্মে নেই')"
                    />
                </div>
                <RadioGroup
                    v-model="often"
                    :label="say('How often', 'কতদিন পরপর')"
                    :options="[
                        { value: 'day', label: say('Every day', 'প্রতিদিন') },
                        {
                            value: 'week',
                            label: say('Every week', 'প্রতি সপ্তাহে'),
                            hint: say('On Sunday morning', 'রবিবার সকালে'),
                        },
                        { value: 'never', label: say('Never', 'কখনও না') },
                    ]"
                />
                <div>
                    <Switch
                        v-model="wifi"
                        :label="say('Send photos only over Wi-Fi', 'শুধু ওয়াই-ফাইয়ে ছবি পাঠান')"
                        :hint="say('Saves mobile data', 'মোবাইল ডেটা বাঁচে')"
                    />
                    <Switch :model-value="false" :label="say('Lock after 5 minutes', '৫ মিনিট পর লক হবে')" />
                    <Switch
                        :model-value="true"
                        disabled
                        :label="say('Set by your administrator', 'অ্যাডমিন ঠিক করেছেন')"
                    />
                </div>
                <div>
                    <SegmentedControl
                        v-model="view"
                        :label="say('View', 'দেখার ধরন')"
                        :options="[
                            { value: 'table', label: say('Table', 'টেবিল'), icon: icons.iconTable },
                            { value: 'map', label: say('Map', 'মানচিত্র'), icon: icons.iconMap },
                            { value: 'chart', label: say('Charts', 'চার্ট'), icon: icons.iconBarChart },
                        ]"
                    />
                </div>
            </div>
        </section>

        <section id="states">
            <h2>{{ say('States and labels', 'অবস্থা ও লেবেল') }}</h2>
            <div class="g-states">
                <StatusChip v-for="(_, s) in STATES" :key="s" :state="s as RecordState" />
            </div>
            <div class="ui-cluster">
                <StatusChip state="received" filled />
                <StatusChip state="sending" filled />
                <StatusChip state="approved" filled />
                <StatusChip state="has_issues" filled />
                <StatusChip state="rejected" filled />
            </div>
            <div class="ui-cluster">
                <Chip :pressed="chip" @click="chip = !chip">{{ say('Only mine', 'শুধু আমার') }}</Chip>
                <Menu
                    placement="below-start"
                    :items="[
                        { id: 'union', label: say('Union', 'ইউনিয়ন'), checked: columns.union },
                        { id: 'by', label: say('Collected by', 'সংগ্রহ করেছেন'), checked: columns.by },
                    ]"
                    @choose="columns[$event as 'union'] = !columns[$event as 'union']"
                >
                    <template #trigger="{ props }"
                        ><Chip v-bind="props" menu active>{{
                            say('Union: Boali', 'ইউনিয়ন: বোয়ালী')
                        }}</Chip></template
                    >
                </Menu>
                <Chip removable :remove-label="say('Remove Nasrin Akter', 'নাসরিন আক্তারকে সরান')">{{
                    say('Nasrin Akter', 'নাসরিন আক্তার')
                }}</Chip>
                <Badge :count="3" /><Badge :count="1240" /> <Avatar name="Moushumi Das" /><Avatar
                    name="রহিমা খাতুন"
                /><Avatar name="ক্ষমা" size="s" />
            </div>
        </section>

        <section id="messages">
            <h2>{{ say('Messages', 'বার্তা') }}</h2>
            <div class="ui-stack">
                <Banner :heading="say('Version 4 is ready to publish', 'সংস্করণ ৪ প্রকাশের জন্য প্রস্তুত')">
                    {{ say('It passed its check on a phone.', 'ফোনে পরীক্ষায় ঠিক আছে।') }}
                    <template #actions
                        ><Button kind="text">{{ common('open') }}</Button></template
                    >
                </Banner>
                <Banner tone="success" closable>{{
                    say(
                        'The backup of 26 December was checked and can be restored.',
                        '২৬ ডিসেম্বরের ব্যাকআপ পরীক্ষা করা হয়েছে, এটি ফেরানো যাবে।',
                    )
                }}</Banner>
                <Banner tone="warning" :heading="say('The disk is almost full', 'ডিস্ক প্রায় ভরে গেছে')">{{
                    say('About 9 days are left at the present pace.', 'এভাবে চললে আর প্রায় ৯ দিন চলবে।')
                }}</Banner>
                <Banner tone="error" :heading="say('The form was not published', 'ফর্মটি প্রকাশ হয়নি')">
                    {{
                        say(
                            'Sheet “survey”, row 14: the question “age” is used before it is asked.',
                            '“survey” শিট, সারি ১৪: “age” প্রশ্নটি করার আগেই ব্যবহার হয়েছে।',
                        )
                    }}
                    <template #actions
                        ><Button kind="text">{{ common('try_again') }}</Button></template
                    >
                </Banner>
                <ErrorSummary
                    ref="problems"
                    :problems="[
                        {
                            field: 'email',
                            text: say('E-mail address: not complete', 'ই-মেইল ঠিকানা: সম্পূর্ণ নয়'),
                        },
                    ]"
                />
                <div class="ui-cluster">
                    <Button @click="showSnack(say('Form saved', 'ফর্ম সংরক্ষণ হয়েছে'))">{{
                        say('Short message', 'ছোট বার্তা')
                    }}</Button>
                    <Button
                        @click="
                            showSnack(say('Record moved to the bin', 'রেকর্ড ট্র্যাশে গেছে'), {
                                label: common('undo'),
                                run: () => showSnack(say('Record is back', 'রেকর্ড ফিরে এসেছে')),
                            })
                        "
                        >{{ say('Message with undo', 'ফেরানোর সুযোগসহ বার্তা') }}</Button
                    >
                    <Button @click="dialog = true">{{ say('Open dialog', 'ডায়ালগ খুলুন') }}</Button>
                    <Button @click="sheet = true">{{ say('Open sheet', 'শিট খুলুন') }}</Button>
                    <Button kind="danger-text" @click="ask">{{
                        say('Ask before deleting', 'মোছার আগে জিজ্ঞাসা')
                    }}</Button>
                    <Button kind="text" @click="problems?.focus()">{{
                        say('Show problems', 'সমস্যা দেখান')
                    }}</Button>
                </div>
            </div>
            <Dialog v-model:open="dialog" :title="say('Invite a person', 'কাউকে আমন্ত্রণ জানান')">
                <TextField
                    autofocus
                    model-value=""
                    type="email"
                    :label="say('E-mail address', 'ই-মেইল ঠিকানা')"
                />
                <Combobox v-model="village" :options="villages" :label="say('Village', 'গ্রাম')" />
                <DateField v-model="day" :label="say('Access until', 'কত দিন পর্যন্ত')" />
                <template #actions="{ close }">
                    <Button kind="text" @click="close">{{ common('cancel') }}</Button>
                    <Button kind="filled" @click="close">{{ say('Send invitation', 'আমন্ত্রণ পাঠান') }}</Button>
                </template>
            </Dialog>
            <BottomSheet v-model:open="sheet" :title="say('Contents', 'সূচিপত্র')">
                <ul class="ui-list">
                    <ListRow
                        button
                        :title="say('1. Household', '১. খানা')"
                        :note="say('5 of 5 answered', '৫টির ৫টি উত্তর হয়েছে')"
                        @press="sheet = false"
                    />
                    <ListRow
                        button
                        :title="say('2. Water', '২. পানি')"
                        :note="say('2 of 6 answered', '৬টির ২টি উত্তর হয়েছে')"
                        @press="sheet = false"
                    />
                </ul>
            </BottomSheet>
        </section>

        <section id="loading">
            <h2>{{ say('Waiting, nothing, trouble', 'অপেক্ষা, শূন্য, সমস্যা') }}</h2>
            <div class="g-fields">
                <Skeleton :lines="4" />
                <div class="ui-stack">
                    <ProgressBar
                        :label="say('Sending photos', 'ছবি পাঠানো হচ্ছে')"
                        :value="12"
                        :max="30"
                        :amount="say('12 of 30 MB', '৩০ MB-র ১২ MB')"
                    />
                    <ProgressBar :label="say('Preparing the file', 'ফাইল তৈরি হচ্ছে')" />
                </div>
                <EmptyState
                    :level="3"
                    :icon="icons.iconDescription"
                    :heading="say('No forms yet', 'এখনও কোনো ফর্ম নেই')"
                    :text="
                        say(
                            'Upload an XLSForm, or build one here question by question.',
                            'একটি XLSForm আপলোড করুন, অথবা এখানেই একটি একটি প্রশ্ন দিয়ে তৈরি করুন।',
                        )
                    "
                >
                    <template #actions
                        ><Button kind="filled">{{ say('New form', 'নতুন ফর্ম') }}</Button></template
                    >
                </EmptyState>
                <AsyncView v-slot="{ data }" :of="failing">{{ data }}</AsyncView>
            </div>
        </section>

        <section id="lists">
            <h2>{{ say('Lists, tabs, cards', 'তালিকা, ট্যাব, কার্ড') }}</h2>
            <Breadcrumbs
                :items="[
                    { label: say('Projects', 'প্রকল্প'), to: 'home' },
                    { label: say('Safe water', 'নিরাপদ পানি'), to: 'data' },
                ]"
            />
            <div class="g-fields">
                <Tabs
                    v-model="tab"
                    :label="say('Outbox', 'আউটবক্স')"
                    :tabs="[
                        { id: 'waiting', label: say('Waiting', 'অপেক্ষায়'), count: 3 },
                        { id: 'sent', label: say('Sent', 'পাঠানো হয়েছে') },
                    ]"
                >
                    <template #waiting>
                        <ul class="ui-list">
                            <ListRow v-for="i in 3" :key="i" :title="record(i).head" :note="record(i).id">
                                <template #end
                                    ><StatusChip :state="i === 1 ? 'sending' : 'waiting'"
                                /></template>
                            </ListRow>
                        </ul>
                    </template>
                    <template #sent
                        ><p>{{ common('nothing_here') }}</p></template
                    >
                </Tabs>
                <Card
                    :heading="say('Safe water project', 'নিরাপদ পানি প্রকল্প')"
                    :note="say('4 forms · 1,240 records', '৪টি ফর্ম · ১,২৪০টি রেকর্ড')"
                    :level="3"
                >
                    <template #end
                        ><IconButton small :icon="icons.iconMoreVert" :label="common('more_options')"
                    /></template>
                    <p>
                        {{
                            say(
                                'Tube wells and latrines in four unions of Gaibandha.',
                                'গাইবান্ধার চারটি ইউনিয়নের নলকূপ ও পায়খানা।',
                            )
                        }}
                    </p>
                    <template #actions
                        ><Button kind="tonal">{{ common('open') }}</Button></template
                    >
                </Card>
            </div>
        </section>

        <section id="table">
            <h2>{{ say('A short table', 'ছোট টেবিল') }}</h2>
            <DataTable
                :label="say('Unions', 'ইউনিয়ন')"
                :list="{
                    rows: [
                        { u: 'Boali', n: 394, d: 12 },
                        { u: 'Kholahati', n: 333, d: 9 },
                        { u: 'Lakshmipur', n: 254, d: 1450 },
                    ],
                }"
                :row-id="(r) => r.u"
                sort-here
                :columns="[
                    { key: 'u', label: say('Union', 'ইউনিয়ন'), value: (r) => r.u, sortable: true },
                    {
                        key: 'n',
                        label: say('Records', 'রেকর্ড'),
                        value: (r) => r.n,
                        number: true,
                        sortable: true,
                    },
                    {
                        key: 'd',
                        label: say('Drafts', 'খসড়া'),
                        value: (r) => r.d,
                        number: true,
                        sortable: true,
                    },
                ]"
            />
            <DataTable
                :label="say('Empty list', 'খালি তালিকা')"
                :list="{ rows: [], error: new ApiError(403, 'not_allowed') }"
                :row-id="() => ''"
                :columns="[{ key: 'x', label: 'x' }]"
            />
        </section>

        <section id="charts">
            <h2>{{ say('Charts', 'চার্ট') }}</h2>
            <div class="g-charts">
                <BarChart
                    :title="say('What is the main source of drinking water?', 'খাবার পানির প্রধান উৎস কোনটি?')"
                    :note="say('1,240 households', '১,২৪০টি খানা')"
                    :unit="say('Households', 'খানা')"
                    :of="1240"
                    :rows="[
                        { label: say('Tube well', 'নলকূপ'), value: 702 },
                        { label: say('Deep tube well', 'গভীর নলকূপ'), value: 311 },
                        { label: say('Piped water', 'পাইপের পানি'), value: 148 },
                        {
                            label: say(
                                'Pond, river or canal without treatment',
                                'পুকুর, নদী বা খালের অপরিশোধিত পানি',
                            ),
                            value: 79,
                        },
                        { label: say('Rainwater', 'বৃষ্টির পানি'), value: 0 },
                    ]"
                />
                <StackedBarChart
                    shares
                    :title="say('Who fetches the water', 'কে পানি আনেন')"
                    :groups="['Boali', 'Kholahati', 'Lakshmipur', 'Badiakhali']"
                    :series="[
                        { key: 'w', label: say('Women', 'নারী'), values: [220, 190, 130, 160] },
                        { key: 'm', label: say('Men', 'পুরুষ'), values: [60, 80, 55, 41] },
                        { key: 'g', label: say('Girls', 'মেয়ে'), values: [80, 41, 60, 48] },
                        { key: 'b', label: say('Boys', 'ছেলে'), values: [34, 22, 9, 10] },
                    ]"
                />
                <LineChart
                    :title="say('Records received each week', 'প্রতি সপ্তাহে পাওয়া রেকর্ড')"
                    :first="say('Week', 'সপ্তাহ')"
                    :points="
                        Array.from({ length: 12 }, (_, i) => formatDate(new Date(2026, 8, 28 + i * 7), 'day'))
                    "
                    :series="[
                        {
                            key: 'g',
                            label: say('Gaibandha', 'গাইবান্ধা'),
                            values: [12, 40, 66, 82, 120, 131, 110, 140, 152, 149, 171, 180],
                        },
                        {
                            key: 'k',
                            label: say('Kurigram', 'কুড়িগ্রাম'),
                            values: [0, 8, 21, 60, 64, 92, 99, 81, 96, 118, 90, 104],
                        },
                    ]"
                />
                <Histogram
                    :title="say('Age of the household head', 'খানা প্রধানের বয়স')"
                    :unit="say('People', 'মানুষ')"
                    :measure="say('Age in years', 'বয়স (বছর)')"
                    :bins="bins(ages, 12)"
                />
                <ColumnChart
                    :title="say('Household size', 'খানার আকার')"
                    :unit="say('Households', 'খানা')"
                    :first="say('Members', 'সদস্য')"
                    :columns="
                        [1, 2, 3, 4, 5, 6, 7, 8].map((n, i) => ({
                            label: formatNumber(n),
                            value: [21, 98, 260, 341, 250, 141, 90, 39][i]!,
                        }))
                    "
                />
                <LineChart
                    :title="say('One series', 'একটি ধারা')"
                    :first="say('Hour', 'ঘণ্টা')"
                    :height="140"
                    :points="Array.from({ length: 9 }, (_, i) => formatNumber(8 + i))"
                    :series="[
                        { key: 'a', label: say('Votes', 'ভোট'), values: [0, 3, 8, 7, 12, 4, 6, 14, 11] },
                    ]"
                />
            </div>
        </section>

        <section id="codes">
            <h2>{{ say('Codes', 'কোড') }}</h2>
            <div class="g-codes">
                <QrCode
                    text="https://obhijatra.example/e#QH7-29K-4MP"
                    :label="
                        say(
                            'QR code that connects a phone to this server',
                            'এই QR কোড ফোনকে সার্ভারের সঙ্গে যুক্ত করে',
                        )
                    "
                />
                <div class="ui-stack">
                    <CodeText
                        large
                        text="QH729K4MP"
                        :groups="3"
                        :label="say('joining code', 'যোগদানের কোড')"
                    />
                    <CodeText
                        text="https://obhijatra.example"
                        :label="say('server address', 'সার্ভারের ঠিকানা')"
                    />
                    <CodeText
                        text="5e1f8a90c2d7443bb6a90e55d81f0c7792ab3d4e6f708192a3b4c5d6e7f80910"
                        :groups="4"
                        :label="say('fingerprint', 'ফিঙ্গারপ্রিন্ট')"
                    />
                </div>
            </div>
        </section>

        <section id="icons">
            <h2>{{ say('Icons', 'আইকন') }}</h2>
            <ul class="g-icons">
                <li v-for="[n, i] in allIcons" :key="n">
                    <Icon :icon="i" /><span>{{ n.slice(4) }}</span>
                </li>
            </ul>
        </section>
    </main>
</template>

<style>
.g-page {
    max-inline-size: 68rem;
    margin-inline: auto;
    padding: var(--kds-space-32) var(--ui-gutter) var(--kds-space-64);
}

.g-page > section {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    margin-block-start: var(--kds-space-48);
}

.g-page > section > h2 {
    padding-block-end: var(--kds-space-8);
    border-block-end: 1px solid var(--kds-color-divider);
}

.g-narrow {
    max-inline-size: 26rem;
}

.g-fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr));
    gap: var(--kds-space-24) var(--kds-space-32);
    align-items: start;
}

.g-end {
    align-self: end;
}

.g-states {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 12rem), 1fr));
    gap: var(--kds-space-12);
}

.g-charts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 26rem), 1fr));
    gap: var(--kds-space-48);
}

.g-codes {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-32);
}

.g-codes > .ui-stack {
    flex: 1 1 18rem;
    min-inline-size: 0;
}

.g-icons {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
    gap: var(--kds-space-12);
}

.g-icons > li {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
    min-inline-size: 0;
    font-size: var(--kds-type-caption-size);
    overflow-wrap: anywhere;
}
</style>
