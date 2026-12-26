import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h, ref } from 'vue'

const listProjectSchedulesMock = vi.fn()
const createProjectScheduleMock = vi.fn()
const updateProjectScheduleMock = vi.fn()
const deleteProjectScheduleMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    templates: ref([{ id: 't1', name: 'Deploy' }]),
    loadTemplates: vi.fn(),
  }),
}))

vi.mock('../../../../client', () => ({
  listProjectSchedules: (...args: unknown[]) =>
    listProjectSchedulesMock(...args),
  createProjectSchedule: (...args: unknown[]) =>
    createProjectScheduleMock(...args),
  updateProjectSchedule: (...args: unknown[]) =>
    updateProjectScheduleMock(...args),
  deleteProjectSchedule: (...args: unknown[]) =>
    deleteProjectScheduleMock(...args),
}))

import SchedulesProvider from '../../providers/SchedulesProvider'
import SchedulesList from './SchedulesList.vue'

function mountSchedulesList() {
  return mount(SchedulesProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(SchedulesList),
    },
  })
}

describe('SchedulesList', () => {
  beforeEach(() => {
    listProjectSchedulesMock.mockReset()
    createProjectScheduleMock.mockReset()
    updateProjectScheduleMock.mockReset()
    deleteProjectScheduleMock.mockReset()

    listProjectSchedulesMock.mockResolvedValue({
      data: {
        schedules: [
          {
            id: '1',
            name: 'Nightly',
            slug: 'nightly',
            cron: '0 0 * * *',
            active: true,
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectScheduleMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('renders schedules loaded from the provider', async () => {
    const wrapper = mountSchedulesList()
    await flushPromises()

    expect(wrapper.text()).toContain('Nightly')

    wrapper.unmount()
  })

  it('shows when a schedule runs next and when it ran last', async () => {
    listProjectSchedulesMock.mockResolvedValue({
      data: {
        schedules: [
          {
            id: '1',
            name: 'Nightly',
            slug: 'nightly',
            cron: '0 0 * * *',
            active: true,
            next_run_at: '2031-03-04T02:00:00Z',
            last_run_at: '2030-03-03T02:00:00Z',
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })

    const wrapper = mountSchedulesList()
    await flushPromises()

    expect(wrapper.text()).toContain('Next run')
    expect(wrapper.text()).toContain('Last run')
    expect(wrapper.text()).toContain('2031')
    expect(wrapper.text()).toContain('2030')
    expect(wrapper.text()).not.toContain('Never')

    wrapper.unmount()
  })

  it('shows placeholders for a schedule that is not planned or never ran', async () => {
    const wrapper = mountSchedulesList()
    await flushPromises()

    const cells = wrapper.findAll('tbody td').map((cell) => cell.text())

    expect(cells).toContain('Never')
    expect(cells).toContain('—')

    wrapper.unmount()
  })

  it('removes a schedule from the list after deletion', async () => {
    const wrapper = mountSchedulesList()
    await flushPromises()

    await wrapper.find('button[aria-label="Delete schedule"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectScheduleMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', schedule_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Nightly')

    wrapper.unmount()
  })
})
