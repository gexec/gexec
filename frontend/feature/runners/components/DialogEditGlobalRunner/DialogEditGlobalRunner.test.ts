import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const updateGlobalRunnerMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({
    projects: [{ id: 'p1', name: 'Project 1' }],
  }),
}))

vi.mock('../../../../client', () => ({
  updateGlobalRunner: (...args: unknown[]) => updateGlobalRunnerMock(...args),
}))

import DialogEditGlobalRunner from './DialogEditGlobalRunner.vue'

const runner = {
  id: 'r1',
  name: 'Runner 1',
  slug: 'runner-1',
  token: 'tok',
  project_id: 'p1',
}

async function openDialog() {
  const wrapper = mount(DialogEditGlobalRunner, {
    props: { runner },
    attachTo: document.body,
  })

  await wrapper.find('button').trigger('click')
  await flushPromises()

  return wrapper
}

async function submitForm() {
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

  await new Promise((resolve) => setTimeout(resolve, 300))
  await flushPromises()
}

describe('DialogEditGlobalRunner', () => {
  beforeEach(() => {
    updateGlobalRunnerMock.mockReset()
    updateGlobalRunnerMock.mockResolvedValue({
      data: { ...runner, name: 'Renamed' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('pre-fills the form with the runner values including its project', async () => {
    await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!

    expect(nameInput.value).toBe('Runner 1')
  })

  it('updates the runner', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Renamed'
    nameInput.dispatchEvent(new Event('input'))
    await flushPromises()

    await submitForm()

    expect(updateGlobalRunnerMock).toHaveBeenCalledWith({
      path: { runner_id: 'r1' },
      body: {
        name: 'Renamed',
        slug: 'runner-1',
        token: 'tok',
        project_id: 'p1',
      },
    })
    expect(wrapper.emitted('updated')?.[0]).toEqual([
      { ...runner, name: 'Renamed' },
    ])
  })
})
