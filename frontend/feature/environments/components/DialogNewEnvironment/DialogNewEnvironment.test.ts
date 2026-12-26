import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const createProjectEnvironmentMock = vi.fn()
const addEnvironmentMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../providers/EnvironmentsProvider', () => ({
  useEnvironments: () => ({
    addEnvironment: addEnvironmentMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createProjectEnvironment: (...args: unknown[]) =>
    createProjectEnvironmentMock(...args),
}))

import DialogNewEnvironment from './DialogNewEnvironment.vue'

async function openDialog() {
  const wrapper = mount(DialogNewEnvironment, { attachTo: document.body })

  await wrapper.find('button').trigger('click')
  await flushPromises()

  return wrapper
}

function setInput(selector: string, value: string) {
  const input = document.querySelector<HTMLInputElement>(selector)!
  input.value = value
  input.dispatchEvent(new Event('input'))
}

function click(selector: string) {
  document
    .querySelector<HTMLButtonElement>(selector)!
    .dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
}

async function submitForm() {
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

  await new Promise((resolve) => setTimeout(resolve, 300))
  await flushPromises()
}

describe('DialogNewEnvironment', () => {
  beforeEach(() => {
    createProjectEnvironmentMock.mockReset()
    addEnvironmentMock.mockReset()

    createProjectEnvironmentMock.mockResolvedValue({
      data: { id: '1', name: 'Production' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('adds local secret and value rows and submits them with the environment', async () => {
    const wrapper = await openDialog()

    setInput('input[name="name"]', 'Production')
    setInput('input[name="slug"]', 'production')
    await flushPromises()

    setInput('input[aria-label="New secret name"]', 'API_KEY')
    setInput('input[aria-label="New secret content"]', 'super-secret')
    await flushPromises()

    click('button[aria-label="Add secret"]')
    await flushPromises()

    setInput('input[aria-label="New value name"]', 'STAGE')
    setInput('input[aria-label="New value content"]', 'production')
    await flushPromises()

    click('button[aria-label="Add value"]')
    await flushPromises()

    expect(document.body.textContent).toContain('API_KEY')
    expect(document.body.textContent).toContain('STAGE')

    await submitForm()

    expect(createProjectEnvironmentMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      body: {
        name: 'Production',
        slug: 'production',
        secrets: [{ name: 'API_KEY', kind: 'var', content: 'super-secret' }],
        values: [{ name: 'STAGE', kind: 'var', content: 'production' }],
      },
    })
    expect(addEnvironmentMock).toHaveBeenCalledWith({
      id: '1',
      name: 'Production',
    })

    wrapper.unmount()
  })

  it('removes a secret row before submitting', async () => {
    const wrapper = await openDialog()

    setInput('input[aria-label="New secret name"]', 'API_KEY')
    await flushPromises()
    click('button[aria-label="Add secret"]')
    await flushPromises()

    expect(document.body.textContent).toContain('API_KEY')

    click('button[aria-label="Remove secret"]')
    await flushPromises()

    expect(document.body.textContent).not.toContain('API_KEY')

    wrapper.unmount()
  })

  it('does not add a row with an empty name', async () => {
    const wrapper = await openDialog()

    click('button[aria-label="Add secret"]')
    await flushPromises()

    expect(wrapper.findAllComponents(Select)).toHaveLength(2)
    expect(document.body.textContent).not.toContain('undefined')

    wrapper.unmount()
  })
})
