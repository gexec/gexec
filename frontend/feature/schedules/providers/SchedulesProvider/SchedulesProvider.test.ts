import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectSchedulesMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectSchedules: (...args: unknown[]) =>
    listProjectSchedulesMock(...args),
}))

import SchedulesProvider from './SchedulesProvider.vue'
import { useSchedules } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useSchedules>>

  const Consumer = defineComponent({
    setup() {
      context = useSchedules()
      return () => h('div')
    },
  })

  mount(SchedulesProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('SchedulesProvider', () => {
  beforeEach(() => {
    listProjectSchedulesMock.mockReset()
  })

  it('starts with an empty schedules list', () => {
    const { schedules } = mountWithContext()

    expect(schedules.value).toEqual([])
  })

  it('loads schedules for the selected project', async () => {
    listProjectSchedulesMock.mockResolvedValue({
      data: { schedules: [{ id: '1', name: 'Nightly' }], total: 1 },
      error: undefined,
    })

    const { schedules, loadSchedules } = mountWithContext()

    await loadSchedules()

    expect(listProjectSchedulesMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(schedules.value).toHaveLength(1)
  })

  it('prepends a new schedule', () => {
    const { schedules, addSchedule } = mountWithContext()

    addSchedule({ id: '1', name: 'Nightly' })

    expect(schedules.value).toEqual([{ id: '1', name: 'Nightly' }])
  })

  it('updates an existing schedule by id', () => {
    const { schedules, addSchedule, updateSchedule } = mountWithContext()

    addSchedule({ id: '1', name: 'Nightly' })
    updateSchedule({ id: '1', name: 'Renamed' })

    expect(schedules.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes a schedule by id', () => {
    const { schedules, addSchedule, removeSchedule } = mountWithContext()

    addSchedule({ id: '1', name: 'Nightly' })
    removeSchedule('1')

    expect(schedules.value).toEqual([])
  })
})
