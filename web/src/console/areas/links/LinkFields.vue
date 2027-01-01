<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { FormVersionDetail, LinkSettings, ListOut } from '@/lib/api/types.gen';
import { formatList } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Checkbox from '@/ui/Checkbox.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import NumberField from '../../parts/NumberField.vue';
import PageSection from '../../parts/PageSection.vue';
import WhenField from '../../parts/WhenField.vue';
import { MODES } from './link';
import Prefill from './Prefill.vue';
import { l } from './words';

// What can be chosen about a link, for a new one and for one that exists.
const props = defineProps<{
    errors: Readonly<Record<string, string | undefined>>;
    version: FormVersionDetail;
    lists: readonly ListOut[];
    /** Who answers can be chosen only once: links that people have got already keep their meaning. */
    fixed?: boolean | undefined;
}>();
const name = defineModel<string>('name', { required: true });
const settings = defineModel<LinkSettings>('settings', { required: true });

const list = computed(() => props.lists.find((x) => x.id === settings.value.list));
const reads = computed(() => {
    const names = props.version.files.flatMap((f) => (f.list ? [f.list] : []));
    return names.map((n) => props.lists.find((x) => x.id === n || x.name === n)?.title ?? n);
});
const takesFiles = computed(() => props.version.schema?.fields.some((f) => f.control === 'upload') ?? true);

function choose(mode: string | undefined) {
    const s = settings.value;
    s.mode = mode ?? s.mode;
    if (s.mode !== 'person') Object.assign(s, { list: '', prefill: {} });
}
</script>

<template>
    <PageSection :heading="l('name')" :text="l('name_text')">
        <TextField v-model="name" :label="l('name')" :hint="l('name_hint')" :error="errors['name']" />
    </PageSection>
    <PageSection :heading="l('mode')" :text="l(fixed ? 'mode_fixed' : 'mode_text')">
        <RadioGroup
            v-if="!fixed"
            hide-label
            :label="l('mode')"
            :options="
                MODES.map((value) => ({ value, label: l(`mode_${value}`), hint: l(`mode_${value}_hint`) }))
            "
            :error="errors['mode']"
            :model-value="settings.mode"
            @update:model-value="choose"
        />
        <p v-else>{{ l(`mode_${settings.mode as (typeof MODES)[number]}`) }}</p>
        <template v-if="settings.mode === 'person'">
            <p v-if="fixed">{{ list ? l('list_is', { list: list.title }) : l('list_unseen') }}</p>
            <Banner v-else-if="!lists.length" tone="warning">{{ l('list_none') }}</Banner>
            <Select
                v-else
                v-model="settings.list"
                :label="l('list')"
                :hint="l('list_hint')"
                :placeholder="l('list_choose')"
                :options="
                    lists.map((x) => ({
                        value: x.id,
                        label: l('list_option', { list: x.title, n: x.rows ?? 0 }),
                    }))
                "
                :error="errors['list']"
            />
            <Prefill
                v-if="list"
                v-model="settings.prefill"
                :list="list"
                :schema="version.schema"
                :error="errors['prefill']"
            />
        </template>
    </PageSection>
    <PageSection :heading="l('when')" :text="l('when_text')">
        <WhenField
            v-model="settings.opens_at"
            usual="08:00"
            :label="l('opens')"
            :error="errors['opens_at']"
        />
        <WhenField
            v-model="settings.closes_at"
            usual="18:00"
            :label="l('closes')"
            :error="errors['closes_at']"
        />
        <NumberField
            v-model="settings.max_records"
            optional
            :label="l('most')"
            :hint="l('most_hint')"
            :error="errors['max_records']"
        />
    </PageSection>
    <PageSection :heading="l('texts')" :text="l('texts_text')">
        <TextArea
            v-model="settings.intro"
            optional
            :limit="4000"
            :label="l('intro')"
            :hint="l('intro_hint')"
            :error="errors['intro']"
        />
        <TextArea
            v-model="settings.thanks"
            optional
            :rows="2"
            :limit="2000"
            :label="l('thanks')"
            :hint="l('thanks_hint')"
            :error="errors['thanks']"
        />
        <TextField
            v-model="settings.follow"
            optional
            type="url"
            spellcheck="false"
            placeholder="https://"
            :label="l('follow')"
            :hint="l('follow_hint')"
            :error="errors['follow']"
        />
    </PageSection>
    <PageSection :heading="l('care')" :text="l('care_text')">
        <Checkbox
            v-if="reads.length"
            v-model="settings.share_lists"
            :label="l('share')"
            :hint="l('share_hint', { lists: formatList(reads) })"
            :error="errors['share_lists']"
        />
        <Checkbox v-model="settings.question" :label="l('question')" :hint="l('question_hint')" />
        <Checkbox v-model="settings.keep_drafts" :label="l('keep')" :hint="l('keep_hint')" />
        <NumberField
            v-model="settings.per_hour"
            :label="l('hour')"
            :hint="l('hour_hint')"
            :error="errors['per_hour']"
        />
        <NumberField
            v-if="takesFiles"
            v-model="settings.max_file_mb"
            :label="l('file')"
            :hint="l('file_hint')"
            :error="errors['max_file_mb']"
        />
    </PageSection>
</template>
