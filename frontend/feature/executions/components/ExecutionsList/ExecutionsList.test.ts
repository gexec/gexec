import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'

const listProjectExecutionsMock = vi.fn()
const deleteProjectExecutionMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    templates: { value: [] },
    loadTemplates: vi.fn(),
  }),
}))

const routerPushMock = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPushMock }),
}))

vi.mock('../../../../client', () => ({
  listProjectExecutions: (...args: unknown[]) =>
    listProjectExecutionsMock(...args),
  deleteProjectExecution: (...args: unknown[]) =>
    deleteProjectExecutionMock(...args),
}))

import ExecutionsProvider from '../../providers/ExecutionsProvider'
import ExecutionsList from './ExecutionsList.vue'

function mountExecutionsList() {
  return mount(ExecutionsProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(ExecutionsList),
    },
  })
}

describe('ExecutionsList', () => {
  beforeEach(() => {
    listProjectExecutionsMock.mockReset()
    deleteProjectExecutionMock.mockReset()
    routerPushMock.mockReset()

    listProjectExecutionsMock.mockResolvedValue({
      data: {
        executions: [
          {
            id: '1',
            name: 'Nightly run',
            status: 'success',
            debug: false,
            created_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectExecutionMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('renders executions loaded from the provider', async () => {
    const wrapper = mountExecutionsList()
    await flushPromises()

    expect(wrapper.text()).toContain('Nightly run')

    wrapper.unmount()
  })

  it('navigates to the execution detail page when "view" is clicked', async () => {
    const wrapper = mountExecutionsList()
    await flushPromises()

    await wrapper
      .find('button[aria-label="View execution details"]')
      .trigger('click')

    expect(routerPushMock).toHaveBeenCalledWith({
      name: 'execution-detail',
      params: { execution_id: '1' },
    })

    wrapper.unmount()
  })

  it('removes an execution from the list after deletion', async () => {
    const wrapper = mountExecutionsList()
    await flushPromises()

    await wrapper.find('button[aria-label="Delete execution"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectExecutionMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', execution_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Nightly run')

    wrapper.unmount()
  })
})
