import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import { client } from './api/client.gen'
import router from './router'

// API смонтировано под /api на Go-бэкенде (в dev — через proxy Vite)
client.setConfig({ baseUrl: '/api' })

createApp(App).use(router).mount('#app')
