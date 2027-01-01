<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { useMediaQuery } from '@/ui/use/media';
import { useActs } from './acts';
import { useEditor } from './editor';
import { keys } from './keys';
import { holds, step, type Way } from './model/moving';
import { b } from './words';

// What can be done with a line of the outline, or with all that are selected: one menu for all lines.
const { several, back } = defineProps<{
    /** Selecting several is offered as well. */
    several?: boolean;
    /** The page has no other place for undoing something. */
    back?: boolean;
}>();

const editor = useEditor();
const acts = useActs();
const menu = useTemplateRef<{ show: (from: HTMLElement) => Promise<void> }>('menu');
const touch = useMediaQuery('(pointer: coarse)');
const about = ref<number | null>(null);

const items = computed((): MenuItem[] => {
    const id = about.value;
    const item = id === null ? undefined : editor.outline.byId.get(id);
    if (!item) return [];
    const ids = acts.about(item.id);
    const one = ids.length === 1;
    const inside = holds(item) && !acts.folded.has(item.id);
    const note = (...all: string[]) => (touch.value ? undefined : keys(...all));
    const may = (way: Way) => !!step(editor.outline, ids, way, acts.folded);
    const line = (id: string, label: string, note?: string, more: Partial<MenuItem> = {}): MenuItem => ({
        id,
        label,
        note,
        ...more,
    });
    return [
        ...(back ? [line('undo', common('undo'), note('ctrl', 'Z'), { disabled: !editor.canUndo })] : []),
        ...(one
            ? [
                  line('add', b(inside ? 'add_inside' : 'add_below'), note('ctrl', 'Enter'), {
                      divider: true,
                  }),
              ]
            : []),
        line('up', b('move_up'), note('alt', '↑'), { disabled: !may('up'), divider: true }),
        line('down', b('move_down'), note('alt', '↓'), { disabled: !may('down') }),
        ...(may('in') ? [line('in', b('move_in'), note('alt', '→'))] : []),
        ...(may('out') ? [line('out', b('move_out'), note('alt', '←'))] : []),
        line('duplicate', b('duplicate'), note('ctrl', 'D'), { divider: true }),
        line('copy', common('copy'), note('ctrl', 'C')),
        line('cut', b('cut'), note('ctrl', 'X')),
        line('paste', b(inside ? 'paste_inside' : 'paste_below'), note('ctrl', 'V')),
        ...(acts.canWrap(ids)
            ? [line('group', b('wrap_group'), undefined, { divider: true }), line('repeat', b('wrap_repeat'))]
            : []),
        ...(one && holds(item) ? [line('unwrap', b('unwrap'))] : []),
        ...(one && several
            ? [line('several', b('select_more'), note(b('key_space')), { divider: true })]
            : []),
        line('remove', common('delete'), note('Delete'), { danger: true, divider: !one }),
    ];
});

function choose(what: string) {
    const id = about.value;
    if (id === null) return;
    const ids = acts.about(id);
    if (what === 'undo') acts.undo();
    else if (what === 'add') acts.askType(id);
    else if (what === 'copy' || what === 'cut') acts.copy(ids, what === 'cut');
    else if (what === 'paste') void acts.paste(id);
    else if (what === 'group' || what === 'repeat') acts.wrap(ids, what);
    else if (what === 'unwrap') acts.unwrap(id);
    else if (what === 'duplicate' || what === 'remove') acts[what](ids);
    else if (what === 'several') {
        acts.choosing = true;
        acts.choose([id]);
    } else acts.step(ids, what as Way);
}

defineExpose({
    /** Opens it for this item, hanging from the button that was pressed. */
    show(id: number, from: HTMLElement) {
        about.value = id;
        void menu.value?.show(from);
    },
});
</script>

<template>
    <Menu ref="menu" :items="items" :label="common('actions')" @choose="choose" />
</template>
