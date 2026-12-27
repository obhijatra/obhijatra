<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
defineProps<{ heading: string; answers: [string, string][] }>();
</script>

<template>
    <section>
        <h2 class="ui-title-s">{{ heading }}</h2>
        <dl class="g-answers">
            <div v-for="[q, a] in answers" :key="q">
                <dt>{{ q }}</dt>
                <dd>{{ a }}</dd>
            </div>
        </dl>
    </section>
</template>

<style>
.g-answers {
    margin-block-start: var(--kds-space-8);
    border-block-start: 1px solid var(--kds-color-divider);
}

.g-answers > div {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
    gap: var(--kds-space-4) var(--kds-space-24);
    padding-block: var(--kds-space-12);
    border-block-end: 1px solid var(--kds-color-divider);
}

.g-answers dt {
    color: var(--kds-color-on-surface-variant);
}

.g-answers dd {
    font-weight: var(--kds-weight-strong);
}

@media (max-width: 37.49em) {
    .g-answers > div {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
