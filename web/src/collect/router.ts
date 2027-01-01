// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { nextTick, watch } from 'vue';
import { createRouter, createWebHistory, type RouteComponent, type RouteRecordRaw } from 'vue-router';
import { common, locale } from '@/lib/i18n';
import { again } from '@/lib/lazily';
import { showSnack } from '@/ui/snackbar';
import { moveFocusTo } from '@/ui/use/focus';
import { readAbout } from './state/about';
import { app, people, unfinished } from './state/app';
import { offer } from './state/joining';
import { t } from './words';

declare module 'vue-router' {
    interface RouteMeta {
        /** The page's name in the browser's tab; what a page is about may only be shown inside it. */
        title?: () => string;
        /** Shown without a PIN: joining a server. */
        open?: boolean;
    }
}

const routes: RouteRecordRaw[] = [
    { path: '/', component: () => import('./pages/FormsPage.vue'), meta: { title: () => t('forms') } },
    {
        path: '/drafts',
        component: () => import('./pages/DraftsPage.vue'),
        meta: { title: () => t('drafts') },
    },
    {
        path: '/outbox',
        component: () => import('./pages/OutboxPage.vue'),
        meta: { title: () => t('outbox') },
    },
    { path: '/more', component: () => import('./pages/MorePage.vue'), meta: { title: () => t('more') } },
    {
        path: '/records/:record',
        component: () => import('./pages/RecordPage.vue'),
        meta: { title: () => t('record') },
        props: true,
    },
    {
        path: '/fill/new/:form',
        component: () => import('./pages/FillPage.vue'),
        meta: { title: () => t('filling') },
        props: ({ params, query }) => ({ ...params, about: readAbout(query) }),
    },
    {
        path: '/fill/correct/:corrects',
        component: () => import('./pages/FillPage.vue'),
        meta: { title: () => t('filling') },
        props: true,
    },
    {
        path: '/fill/draft/:draft',
        component: () => import('./pages/FillPage.vue'),
        meta: { title: () => t('filling') },
        props: true,
    },
    {
        path: '/keys/:form',
        component: () => import('./pages/KeysPage.vue'),
        meta: { title: () => t('keys') },
        props: ({ params, query }) => ({ ...params, about: readAbout(query) }),
    },
    {
        path: '/messages',
        component: () => import('./pages/MessagesPage.vue'),
        meta: { title: () => t('messages') },
    },
    {
        path: '/messages/:message',
        component: () => import('./pages/MessagePage.vue'),
        meta: { title: () => t('message') },
        props: true,
    },
    { path: '/lists', component: () => import('./pages/ListsPage.vue'), meta: { title: () => t('lists') } },
    {
        path: '/lists/:list',
        component: () => import('./pages/ListPage.vue'),
        meta: { title: () => t('list') },
        props: true,
    },
    {
        path: '/lists/:list/:row',
        component: () => import('./pages/ListEntryPage.vue'),
        meta: { title: () => t('entry') },
        props: true,
    },
    {
        path: '/settings',
        component: () => import('./pages/SettingsPage.vue'),
        meta: { title: () => t('settings') },
    },
    {
        path: '/pin',
        component: () => import('./pages/ChangePinPage.vue'),
        meta: { title: () => t('pin_change') },
    },
    { path: '/about', component: () => import('./pages/AboutPage.vue'), meta: { title: () => t('about') } },
    {
        path: '/earlier',
        component: () => import('./pages/EarlierPage.vue'),
        meta: { title: () => t('earlier') },
    },
    { path: '/leave', component: () => import('./pages/LeavePage.vue'), meta: { title: () => t('leave') } },
    {
        path: '/join',
        component: () => import('./pages/JoinPage.vue'),
        meta: { title: () => t('join'), open: true },
    },
    {
        path: '/join/type',
        component: () => import('./pages/JoinTypePage.vue'),
        meta: { title: () => t('join_type'), open: true },
    },
    {
        path: '/join/check',
        component: () => import('./pages/JoinCheckPage.vue'),
        meta: { title: () => t('join_check'), open: true },
    },
    {
        path: '/join/pin',
        component: () => import('./pages/ChoosePinPage.vue'),
        meta: { title: () => t('pin_choose'), open: true },
    },
    { path: '/:rest(.*)*', redirect: '/' },
];

for (const route of routes) {
    const { component } = route;
    // Every page is fetched when it is first shown.
    if (component) route.component = () => again(component as () => Promise<RouteComponent>);
}

export const router = createRouter({
    history: createWebHistory('/collect/'),
    routes,
    scrollBehavior: (to, from, saved) => {
        if (saved) return saved;
        return to.path === from.path || to.hash ? false : { top: 0 };
    },
});

router.beforeEach((to, from) => {
    const first = from.matched.length === 0;
    // Somebody began to join and closed the app before choosing a PIN.
    if (first && unfinished.value) return to.path === '/join/pin' ? true : '/join/pin';
    if (first && offer.value) return to.path === '/join/check' ? true : '/join/check';
    if (people.value.length === 0 && !to.meta.open) return '/join';
    return true;
});

// The last person has left, or the office has emptied the device.
watch(people, (now) => {
    if (now.length > 0 || app.state !== 'ready' || router.currentRoute.value.meta.open) return;
    void router.replace('/join');
});

function showTitle(): void {
    const name = router.currentRoute.value.meta.title;
    document.title = [name?.(), common('product_name')].filter(Boolean).join(' – ');
}
watch(locale, showTitle);

router.afterEach(async (to, from, failed) => {
    if (failed) return;
    showTitle();
    // Screen readers go on from the new page's heading; at the start they begin at the top anyway.
    if (from.matched.length === 0 || to.path === from.path) return;
    await nextTick();
    // From a notice straight to the steps that it speaks of; focus also brings them into sight.
    await moveFocusTo(() => document.querySelector<HTMLElement>(to.hash ? `${to.hash} h2` : 'h1'));
});

// A page whose code is not on this device yet, because the connection broke before the service worker
// had stored the whole app.
router.onError(() => showSnack(t('page_missing')));
