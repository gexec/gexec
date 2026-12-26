import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const showProjectExecutionMock = vi.fn()
const streamProjectExecutionMock = vi.fn()
const purgeProjectExecutionMock = vi.fn()

vi.mock('../../../client', () => ({
  showProjectExecution: (...args: unknown[]) =>
    showProjectExecutionMock(...args),
  streamProjectExecution: (...args: unknown[]) =>
    streamProjectExecutionMock(...args),
  purgeProjectExecution: (...args: unknown[]) =>
    purgeProjectExecutionMock(...args),
}))

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

const routerPushMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { execution_id: '1' } }),
  useRouter: () => ({ push: routerPushMock }),
}))

import ExecutionDetail from './ExecutionDetail.vue'

async function* events(...items: unknown[]) {
  for (const item of items) {
    yield item
  }
}

describe('ExecutionDetail', () => {
  beforeEach(() => {
    showProjectExecutionMock.mockReset()
    streamProjectExecutionMock.mockReset()
    streamProjectExecutionMock.mockResolvedValue({ stream: events({}) })
    purgeProjectExecutionMock.mockReset()
    routerPushMock.mockReset()
  })

  it('loads and renders the execution by id from the route', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: {
        id: '1',
        name: 'Nightly run',
        status: 'success',
        template: { name: 'Deploy' },
      },
      error: undefined,
    })
    streamProjectExecutionMock.mockResolvedValue({
      stream: events(
        { type: 'output', id: 'a', content: 'line 1\n' },
        { type: 'output', id: 'b', content: 'line 2\n' },
        { type: 'status', status: 'success' },
        {}
      ),
    })

    const wrapper = mount(ExecutionDetail)
    await flushPromises()

    expect(showProjectExecutionMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', execution_id: '1' },
    })
    expect(wrapper.text()).toContain('Nightly run')
    expect(wrapper.text()).toContain('Deploy')
    expect(wrapper.text()).toContain('line 1')
    expect(wrapper.text()).toContain('line 2')
  })

  it('navigates back to the executions list', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly run' },
      error: undefined,
    })

    const wrapper = mount(ExecutionDetail)
    await flushPromises()

    await wrapper.find('button').trigger('click')

    expect(routerPushMock).toHaveBeenCalledWith({ name: 'executions' })
  })

  it('purges the execution after confirmation', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly run' },
      error: undefined,
    })
    purgeProjectExecutionMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })

    const wrapper = mount(ExecutionDetail, { attachTo: document.body })
    await flushPromises()

    const purgeTrigger = wrapper
      .findAll('button')
      .find((button) => button.text() === 'Purge')
    await purgeTrigger!.trigger('click')
    await flushPromises()

    const confirmButton = Array.from(document.querySelectorAll('button')).find(
      (button) =>
        button.textContent === 'Purge' && button !== purgeTrigger!.element
    )
    confirmButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(purgeProjectExecutionMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', execution_id: '1' },
    })

    wrapper.unmount()
  })

  it('follows the execution of the route via the live stream', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly run', status: 'waiting' },
      error: undefined,
    })

    mount(ExecutionDetail)
    await flushPromises()

    expect(streamProjectExecutionMock).toHaveBeenCalledWith(
      expect.objectContaining({
        path: { project_id: 'p1', execution_id: '1' },
      })
    )
  })

  it('shows the streamed status instead of the loaded one', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly run', status: 'waiting' },
      error: undefined,
    })
    streamProjectExecutionMock.mockResolvedValue({
      stream: events({ type: 'status', status: 'running' }, {}),
    })

    const wrapper = mount(ExecutionDetail)
    await flushPromises()

    expect(wrapper.text()).toContain('Status: running')
    expect(wrapper.text()).not.toContain('Status: waiting')
  })

  it('reloads the execution once the run reached a final status', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly run', status: 'running' },
      error: undefined,
    })
    streamProjectExecutionMock.mockResolvedValue({
      stream: events({ type: 'status', status: 'failure' }, {}),
    })

    mount(ExecutionDetail)
    await flushPromises()

    expect(showProjectExecutionMock).toHaveBeenCalledTimes(2)
  })

  it('tells when live updates are unavailable', async () => {
    showProjectExecutionMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly run' },
      error: undefined,
    })
    streamProjectExecutionMock.mockRejectedValue(new Error('forbidden'))

    const wrapper = mount(ExecutionDetail)
    await flushPromises()

    expect(wrapper.text()).toContain('Live updates are unavailable')
  })
})
