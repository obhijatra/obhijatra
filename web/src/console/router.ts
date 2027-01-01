// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { nextTick, ref, watch } from 'vue';
import {
    createRouter,
    createWebHistory,
    isNavigationFailure,
    NavigationFailureType,
    type RouteLocationNormalized,
    type RouteRecordRaw,
} from 'vue-router';
import { ApiError } from '@/lib/api/client';
import { returns } from '@/lib/api/connection';
import { moveFocusTo } from '@/ui/use/focus';
import type { Loadable, Need } from './area';
import { areas } from './areas';
import { reachable } from './requests';
import { me, start, status } from './session';
import { fromRoute } from './title';
import { fetchMissed, loadAgain, staying, stays } from './version';
import { t } from './words';

declare module 'vue-router' {
    interface RouteMeta {
        /** The page's name in the browser's tab. Pages about one thing call useTitle() as well. */
        title?: () => string;
        /** The right the page needs: for the site, or in the project for pages inside one. */
        needs?: Need;
        /** Shown without the navigation: signing in and what belongs to it. */
        plain?: boolean;
        /** Shown to people who are not signed in. */
        open?: boolean;
        /** Inside a project: the page has its own heading and shows neither the project's nor its tabs. */
        whole?: boolean;
        /** Set by the router. */
        strings?: Loadable;
        project?: boolean;
        tab?: string;
    }
}

const pages = areas.flatMap((a) =>
    (a.routes ?? []).map((r) => ({ ...r, meta: { ...r.meta, strings: a.strings } }) as RouteRecordRaw),
);

const project: RouteRecordRaw = {
    path: '/projects/:project',
    meta: { project: true, title: () => t('project') },
    component: () => import('./frame/ProjectFrame.vue'),
    children: [
        { path: '', component: () => import('./frame/ProjectStart.vue') },
        ...areas.flatMap(({ tab, strings }) =>
            tab
                ? {
                      path: tab.path,
                      meta: { needs: tab.needs, tab: tab.path, title: tab.label, strings },
                      children: tab.routes,
                  }
                : [],
        ),
    ],
};

export const router = createRouter({
    history: createWebHistory(),
    routes: [
        ...pages.filter((p) => p.meta?.plain),
        {
            path: '/',
            component: () => import('./frame/Frame.vue'),
            children: [
                ...pages.filter((p) => !p.meta?.plain),
                project,
                {
                    path: '/:rest(.*)*',
                    meta: { title: () => t('not_found') },
                    component: () => import('./frame/NotFound.vue'),
                },
            ],
        },
    ],
    scrollBehavior(to, from, saved) {
        return saved ?? (to.path === from.path ? false : { top: 0 });
    },
});

/** Why nothing can be shown at all, for example because the server cannot be reached. */
export const failure = ref<unknown>(null);

/** True while a page's script or wording is on its way. */
export const travelling = ref(false);

/** Where somebody wants to go once the server can be reached again. */
let wanted: string | null = null;
watch(returns, async () => {
    if (wanted === null) return;
    await fetchMissed();
    if (wanted !== null) router.push(wanted).catch(() => {});
});

/** Where to go after signing in. Only addresses of this website. */
export function nextFrom(to: RouteLocationNormalized): string {
    const next = to.query['next'];
    return typeof next === 'string' && /^\/(?!\/)/.test(next) ? next : '/';
}

const after = (to: RouteLocationNormalized) =>
    'next' in to.query ? { next: nextFrom(to) } : to.path === '/' ? {} : { next: to.fullPath };

/** Pages that are of no use to somebody who is signed in. */
const BEFORE = new Set<unknown>(['sign-in', 'forgotten', 'setup', 'second-step']);

/** Where somebody is going, or went last. What goes wrong on an earlier way must not call them back. */
let latest: RouteLocationNormalized | undefined;

router.beforeEach(async (to) => {
    travelling.value = true;
    latest = to;
    if (!to.redirectedFrom) stays();
    try {
        await start();
    } catch (e) {
        failure.value = e;
        wanted = to.fullPath;
        return false;
    }
    if (me.value?.must_add_second_step) {
        if (to.name !== 'second-step') return { name: 'second-step', query: after(to) };
    } else if (me.value) {
        if (BEFORE.has(to.name)) return nextFrom(to);
    } else if (status.value?.setup_needed) {
        if (to.name !== 'setup') return { name: 'setup' };
    } else if (to.name === 'setup' || !to.meta.open) {
        return { name: 'sign-in', query: to.name === 'setup' ? {} : after(to) };
    }
    await Promise.all(to.matched.map((r) => r.meta.strings?.load()));
    return true;
});

// The script or the wording of a page did not arrive.
router.onError(async (e, to, from) => {
    await staying();
    if (to !== latest) return;
    travelling.value = false;
    const there = await reachable();
    if (there) await fetchMissed();
    if (to !== latest) return;
    if (there) {
        if (!loadAgain(to.fullPath)) failure.value = e;
        return;
    }
    // Without a connection the page on screen stays, and the other one opens when it is back.
    wanted = to.fullPath;
    if (from.matched.length === 0) failure.value = new ApiError(0, 'no_connection');
});

/** The first heading of what has just been shown: of a tab when only that has changed. */
const heading = () => {
    const main = document.querySelector('main');
    return main?.querySelector<HTMLElement>('[data-start]') ?? main?.querySelector('h1') ?? main;
};

let late: MutationObserver | undefined;

/** The heading of a page about one thing, such as a person, comes when that has been fetched. */
function waitForHeading(): void {
    const main = document.activeElement;
    if (main?.localName !== 'main') return;
    late = new MutationObserver(() => {
        const here = document.activeElement === main;
        if (here && heading() === main) return;
        late?.disconnect();
        if (here) void moveFocusTo(heading);
    });
    late.observe(main, { childList: true, subtree: true });
}

router.afterEach(async (to, from, failed) => {
    travelling.value = false;
    // Whoever presses the link of the page they are on wants to stay there.
    if (isNavigationFailure(failed, NavigationFailureType.duplicated)) {
        latest = to;
        wanted = null;
    }
    if (failed) return;
    wanted = null;
    failure.value = null;
    fromRoute.value = to.meta.title ?? (() => '');
    // Screen readers go on from the new page's heading. Not at the start, where they begin at the top
    // by themselves, and not when only a filter in the address has changed.
    if (from.matched.length === 0 || to.path === from.path) return;
    late?.disconnect();
    await nextTick();
    await moveFocusTo(heading);
    waitForHeading();
});

/** Tries to open the page in the address again, after `failure`. */
export async function retry(): Promise<void> {
    failure.value = null;
    await router.replace(location.pathname + location.search + location.hash);
}
