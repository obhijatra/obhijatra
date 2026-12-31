// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onResize } from '@/ui/use/resize';
import { nextTick, onBeforeUnmount, onMounted, ref, type Ref, watch } from 'vue';
import { giveLook, type Scheme } from '@/ui/theme/theme';

const KEY = 'obhijatra.live-screen-size';
/** Smaller than this nobody reads it from the last row. What is still too long can be scrolled. */
const SMALLEST = 0.55;

function kept(): number {
    try {
        const n = Number(localStorage.getItem(KEY));
        return n >= 0.5 && n <= 2 ? n : 1;
    } catch {
        return 1;
    }
}

/**
 * The size of everything on the screen in the room. It grows with the window, so that a projector and a laptop
 * show the same picture, and the person at the computer can change it. What does not fit is made smaller,
 * because the audience cannot scroll a wall.
 */
export function useFit(
    stage: Readonly<Ref<HTMLElement | null>>,
    look: () => Scheme,
    /** When this changes, another page is shown, and it is measured from the start. */
    page: () => string,
) {
    const wish = ref(kept());
    const cut = ref(false);
    let fit = 1;

    const show = () => {
        const { innerWidth: w, innerHeight: h } = window;
        // 1920 × 1080 gives 24 px. On a phone the letters keep the size they have elsewhere.
        const base = Math.max(14, Math.min(w / 80, h / 45));
        return `${(base * wish.value * fit).toFixed(2)}px`;
    };
    const tooLarge = () => {
        const el = stage.value;
        return !!el && (el.scrollHeight > el.clientHeight + 2 || el.scrollWidth > el.clientWidth + 2);
    };

    async function measure(afresh: boolean) {
        await nextTick();
        if (afresh) fit = 1;
        const root = document.documentElement;
        const use = (f: number) => {
            fit = f;
            root.style.fontSize = show();
            return !tooLarge();
        };
        if (!use(fit)) {
            let [low, high] = [SMALLEST, fit];
            for (let i = 0; i < 6; i++) {
                const middle = (low + high) / 2;
                if (use(middle)) low = middle;
                else high = middle;
            }
            cut.value = !use(low);
        } else cut.value = false;
        giveLook({ scheme: look(), fontSize: show() });
    }

    const again = () => void measure(true);
    let stop = () => {};
    // What comes later, such as another idea, makes the page longer.
    watch(
        stage,
        (el) => {
            stop();
            if (el?.firstElementChild) stop = onResize([el.firstElementChild], () => void measure(false));
        },
        { flush: 'post' },
    );
    onMounted(() => {
        again();
        addEventListener('resize', again);
        void document.fonts.ready.then(again);
    });
    onBeforeUnmount(() => {
        stop();
        removeEventListener('resize', again);
        giveLook(null);
    });
    watch([page, look, wish], again);

    return {
        /** Even the smallest size does not show everything. */
        cut,
        larger(by: number) {
            wish.value = Math.min(2, Math.max(0.5, Math.round((wish.value + by) * 10) / 10));
            try {
                localStorage.setItem(KEY, String(wish.value));
            } catch {
                // It lasts until the page is closed.
            }
        },
    };
}
