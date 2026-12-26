import type { Event, ListProjectEventsData } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useEvents, provideEventsContext] = createContext<{
  events: Ref<Event[]>
  total: Ref<number>
  isLoading: Ref<boolean>
  loadEvents: (query?: ListProjectEventsData['query']) => Promise<void>
}>('Events')
