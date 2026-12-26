import type { Event, ListGlobalEventsData } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useGlobalEvents, provideGlobalEventsContext] = createContext<{
  events: Ref<Event[]>
  total: Ref<number>
  isLoading: Ref<boolean>
  loadEvents: (query?: ListGlobalEventsData['query']) => Promise<void>
}>('GlobalEvents')
