<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconCheck, iconError, iconWarning } from '@/ui/icons/icons';
import type { Changed } from './schema';
import { f } from './words';

// What the draft changes against the version in use, and what that means for earlier answers.
const props = defineProps<{ changes: Changed[] }>();
const LOOK = {
    danger: { icon: iconError, heading: 'changes_danger' },
    warn: { icon: iconWarning, heading: 'changes_warn' },
    safe: { icon: iconCheck, heading: 'changes_safe' },
} as const;
const levels = computed(() =>
    (['danger', 'warn', 'safe'] as const).flatMap((level) => {
        const rows = props.changes.filter((c) => c.level === level);
        return rows.length ? [{ level, rows, ...LOOK[level] }] : [];
    }),
);
// Harmless changes can be many, and nobody has to read them all.
const FEW = 5;
const all = ref(false);
</script>

<template>
    <section v-for="{ level, rows, icon, heading } in levels" :key="level" class="changes">
        <h3 class="ui-strong">{{ f(heading, { n: rows.length }) }}</h3>
        <ul :class="['changes-list', `changes-${level}`]">
            <li v-for="(c, i) in level === 'safe' && !all ? rows.slice(0, FEW) : rows" :key="i">
                <Icon :icon="icon" size="s" />
                <div>
                    <p>
                        <span class="ui-strong">{{ c.question }}</span>
                        <code v-if="c.question !== c.path" class="ui-caption ui-muted">{{ c.path }}</code>
                    </p>
                    <p>
                        {{ c.what
                        }}<template v-if="c.from && c.to"
                            >: {{ f('from_to', { from: c.from, to: c.to }) }}</template
                        ><template v-else-if="c.from || c.to">: {{ c.from || c.to }}</template>
                    </p>
                    <p v-if="c.means" class="ui-muted">{{ c.means }}</p>
                </div>
            </li>
        </ul>
        <div v-if="level === 'safe' && !all && rows.length > FEW">
            <Button kind="text" class="c-flush" @click="all = true">
                {{ f('changes_all', { n: rows.length }) }}
            </Button>
        </div>
    </section>
</template>

<style>
.changes {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-4);
}

.changes-list {
    margin: 0;
    padding: 0;
    list-style: none;
}

.changes-list > li {
    display: flex;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-8);
    overflow-wrap: anywhere;
}

.changes-list > li + li {
    border-block-start: 1px solid var(--kds-color-divider);
}

.changes-list .ui-icon {
    margin-block-start: 3px;
    color: var(--kds-color-on-surface-variant);
}

.changes-list code {
    margin-inline-start: var(--kds-space-8);
}

.changes-danger .ui-icon {
    color: var(--kds-color-error);
}

.changes-warn .ui-icon {
    color: var(--kds-color-warning);
}
</style>
