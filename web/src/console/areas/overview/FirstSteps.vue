<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { ProjectOut } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle } from '@/ui/icons/icons';
import { useAsync } from '@/ui/use/async';
import { can } from '../../session';
import { t } from '../../words';

// How to begin on a new server. It stays until the first record has arrived.
const props = defineProps<{ projects: readonly ProjectOut[] }>();

const project = computed(() => props.projects[0]);
const at = (tab: string) => (project.value ? `/projects/${project.value.id}/${tab}` : undefined);
const people = useAsync((signal) =>
    can('people.read') ? call('GET /api/v1/people', { signal, background: true }) : Promise.resolve([]),
);

const steps = computed(() => [
    {
        done: !!project.value,
        title: t('first_project'),
        text: t('first_project_text'),
        label: t('project_new'),
        to: '/projects?new',
    },
    {
        done: props.projects.some((p) => p.forms > 0),
        title: t('first_form'),
        text: t('first_form_text'),
        label: t('first_form_do'),
        to: at('forms'),
    },
    {
        done: (people.data?.length ?? 0) > 1,
        title: t('first_team'),
        text: t('first_team_text'),
        label: t('first_team_do'),
        to: at('team'),
    },
    {
        done: false,
        title: t('first_device'),
        text: t('first_device_text'),
        label: t('first_device_do'),
        to: at('team'),
    },
]);
const next = computed(() => steps.value.findIndex((s) => !s.done));
</script>

<template>
    <section class="ui-stack">
        <div>
            <h2 class="ui-title">{{ t('first') }}</h2>
            <p class="ui-muted">{{ t('first_text') }}</p>
        </div>
        <ol class="c-first">
            <li
                v-for="(s, i) in steps"
                :key="s.title"
                :class="{ 'c-first-now': i === next, 'c-first-done': s.done }"
            >
                <span class="c-first-mark" aria-hidden="true">
                    <Icon v-if="s.done" :icon="iconCheckCircle" />
                    <template v-else>{{ t('number', { n: i + 1 }) }}</template>
                </span>
                <div class="c-first-text">
                    <h3 class="ui-title-s">
                        {{ s.title
                        }}<span v-if="s.done" class="ui-visually-hidden">, {{ t('first_done') }}</span>
                    </h3>
                    <p class="ui-muted">{{ s.text }}</p>
                </div>
                <Button v-if="s.to && !s.done" :kind="i === next ? 'filled' : 'text'" :to="s.to">{{
                    s.label
                }}</Button>
            </li>
        </ol>
    </section>
</template>

<style>
.c-first {
    padding: 0;
    border-block-end: 1px solid var(--kds-color-divider);
    list-style: none;
}

.c-first > li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-12) var(--kds-space-16);
    padding-block: var(--kds-space-16);
    border-block-start: 1px solid var(--kds-color-divider);
}

.c-first-mark {
    display: grid;
    flex: none;
    place-items: center;
    align-self: flex-start;
    inline-size: 2rem;
    block-size: 2rem;
    border: 1px solid var(--kds-color-outline);
    border-radius: 50%;
    font-weight: var(--kds-weight-strong);
}

.c-first-done > .c-first-mark {
    border-color: transparent;
    color: var(--kds-color-success);
}

.c-first-now > .c-first-mark {
    border-color: transparent;
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
}

.c-first-text {
    flex: 1 1 16rem;
    min-inline-size: 0;
    max-inline-size: 44rem;
}

.c-first > li > .ui-button {
    margin-inline-start: auto;
}
</style>
