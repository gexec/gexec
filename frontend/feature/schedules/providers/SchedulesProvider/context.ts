import type { Schedule } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useSchedules, provideSchedulesContext] = createContext<{
  schedules: Ref<Schedule[]>
  isLoading: Ref<boolean>
  loadSchedules: () => Promise<void>
  addSchedule: (schedule: Schedule) => void
  updateSchedule: (schedule: Schedule) => void
  removeSchedule: (id: string) => void
}>('schedules')
