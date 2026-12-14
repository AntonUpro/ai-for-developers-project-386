import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import BookingPage from '../views/BookingPage.vue'
import BookingsPage from '../views/BookingsPage.vue'
import EventTypesPage from '../views/EventTypesPage.vue'
import HomePage from '../views/HomePage.vue'

export const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'home',
    component: HomePage,
  },
  {
    path: '/book',
    name: 'booking',
    component: BookingPage,
  },
  {
    path: '/event-types',
    name: 'event-types',
    component: EventTypesPage,
  },
  {
    path: '/bookings',
    name: 'bookings',
    component: BookingsPage,
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

export default router
