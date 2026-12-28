import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const updateProjectRunnerMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  updateProjectRunner: (...args: unknown[]) => updateProjectRunnerMock(...args),
}))

import DialogEditRunner from './DialogEditRunner.vue'

const runner = {
  id: 'r1',
  name: 'Runner 1',
  slug: 'runner-1',
  token: 'old-token',
}

async function openDialog() {
  const wrapper = mount(DialogEditRunner, {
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

describe('DialogEditRunner', () => {
  beforeEach(() => {
    updateProjectRunnerMock.mockReset()
    updateProjectRunnerMock.mockResolvedValue({
      data: { ...runner, name: 'Renamed' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('pre-fills the form with the runner values', async () => {
    await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    const tokenInput = document.querySelector<HTMLInputElement>(
      'input[name="token"]'
    )!

    expect(nameInput.value).toBe('Runner 1')
    expect(tokenInput.value).toBe('old-token')
  })

  it('updates the runner and emits the returned data', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Renamed'
    nameInput.dispatchEvent(new Event('input'))
    await flushPromises()

    await submitForm()

    expect(updateProjectRunnerMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', runner_id: 'r1' },
      body: { name: 'Renamed', slug: 'runner-1', token: 'old-token' },
    })
    expect(wrapper.emitted('updated')?.[0]).toEqual([
      { ...runner, name: 'Renamed' },
    ])
  })
})
