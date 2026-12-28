import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const createProjectRunnerMock = vi.fn()
const addRunnerMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../providers/RunnersProvider', () => ({
  useRunners: () => ({
    addRunner: addRunnerMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createProjectRunner: (...args: unknown[]) => createProjectRunnerMock(...args),
}))

import DialogNewRunner from './DialogNewRunner.vue'

async function openDialog() {
  const wrapper = mount(DialogNewRunner, { attachTo: document.body })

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

describe('DialogNewRunner', () => {
  beforeEach(() => {
    createProjectRunnerMock.mockReset()
    addRunnerMock.mockReset()

    createProjectRunnerMock.mockResolvedValue({
      data: { id: '1', name: 'Runner 1' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('creates a runner with the entered fields', async () => {
    await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Primary runner'
    nameInput.dispatchEvent(new Event('input'))

    const slugInput =
      document.querySelector<HTMLInputElement>('input[name="slug"]')!
    slugInput.value = 'primary-runner'
    slugInput.dispatchEvent(new Event('input'))

    const tokenInput = document.querySelector<HTMLInputElement>(
      'input[name="token"]'
    )!
    tokenInput.value = 'secret-token'
    tokenInput.dispatchEvent(new Event('input'))
    await flushPromises()

    await submitForm()

    expect(createProjectRunnerMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      body: {
        name: 'Primary runner',
        slug: 'primary-runner',
        token: 'secret-token',
      },
    })
    expect(addRunnerMock).toHaveBeenCalledWith({ id: '1', name: 'Runner 1' })
  })
})
