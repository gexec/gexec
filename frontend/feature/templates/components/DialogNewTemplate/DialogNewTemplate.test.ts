import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const createProjectTemplateMock = vi.fn()
const loadRepositoriesMock = vi.fn()
const loadInventoriesMock = vi.fn()
const loadEnvironmentsMock = vi.fn()
const loadCredentialsMock = vi.fn()
const addTemplateMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/repositories/providers/RepositoriesProvider', () => ({
  useRepositories: () => ({
    repositories: ref([{ id: 'r1', name: 'Repo 1' }]),
    loadRepositories: loadRepositoriesMock,
  }),
}))

vi.mock('@/feature/inventories/providers/InventoriesProvider', () => ({
  useInventories: () => ({
    inventories: ref([{ id: 'i1', name: 'Inventory 1' }]),
    loadInventories: loadInventoriesMock,
  }),
}))

vi.mock('@/feature/environments/providers/EnvironmentsProvider', () => ({
  useEnvironments: () => ({
    environments: ref([{ id: 'e1', name: 'Environment 1' }]),
    loadEnvironments: loadEnvironmentsMock,
  }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    loadCredentials: loadCredentialsMock,
  }),
}))

vi.mock('../../providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    addTemplate: addTemplateMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createProjectTemplate: (...args: unknown[]) =>
    createProjectTemplateMock(...args),
}))

import DialogNewTemplate from './DialogNewTemplate.vue'

async function openDialog() {
  const wrapper = mount(DialogNewTemplate, { attachTo: document.body })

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

describe('DialogNewTemplate', () => {
  beforeEach(() => {
    createProjectTemplateMock.mockReset()
    loadRepositoriesMock.mockReset()
    loadInventoriesMock.mockReset()
    loadEnvironmentsMock.mockReset()
    loadCredentialsMock.mockReset()
    addTemplateMock.mockReset()

    createProjectTemplateMock.mockResolvedValue({
      data: { id: '1', name: 'Deploy' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads sibling resources when opened', async () => {
    await openDialog()

    expect(loadRepositoriesMock).toHaveBeenCalled()
    expect(loadInventoriesMock).toHaveBeenCalled()
    expect(loadEnvironmentsMock).toHaveBeenCalled()
    expect(loadCredentialsMock).toHaveBeenCalled()
  })

  it('creates a template with the selected repository and local surveys/vaults', async () => {
    const wrapper = await openDialog()

    setInput('input[name="name"]', 'Deploy')
    setInput('input[name="slug"]', 'deploy')
    await flushPromises()

    // Form select order: repository_id, inventory_id, environment_id
    const formSelects = wrapper.findAllComponents(Select)
    formSelects[0].vm.$emit('update:modelValue', 'r1')
    await flushPromises()

    setInput('input[aria-label="New survey name"]', 'region')
    setInput('input[aria-label="New survey title"]', 'Region')
    await flushPromises()

    click('button[aria-label="Add survey"]')
    await flushPromises()

    expect(document.body.textContent).toContain('region')

    setInput('input[aria-label="New vault name"]', 'vault-secret')
    await flushPromises()

    click('button[aria-label="Add vault"]')
    await flushPromises()

    expect(document.body.textContent).toContain('vault-secret')

    await submitForm()

    expect(createProjectTemplateMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      body: expect.objectContaining({
        name: 'Deploy',
        slug: 'deploy',
        repository_id: 'r1',
        inventory_id: undefined,
        environment_id: undefined,
        surveys: [
          expect.objectContaining({
            name: 'region',
            title: 'Region',
            kind: 'string',
            values: [],
          }),
        ],
        vaults: [
          expect.objectContaining({
            name: 'vault-secret',
            kind: 'password',
          }),
        ],
      }),
    })
    expect(addTemplateMock).toHaveBeenCalledWith({ id: '1', name: 'Deploy' })

    wrapper.unmount()
  })

  it('builds enum survey values locally before adding the survey row', async () => {
    const wrapper = await openDialog()

    setInput('input[aria-label="New survey name"]', 'size')
    await flushPromises()

    const surveyKindSelect = wrapper.findAllComponents(Select)[3]
    surveyKindSelect.vm.$emit('update:modelValue', 'enum')
    await flushPromises()

    setInput('input[aria-label="New survey value name"]', 'small')
    setInput('input[aria-label="New survey value value"]', 's')
    await flushPromises()

    click('button[aria-label="Add survey value"]')
    await flushPromises()

    expect(document.body.textContent).toContain('small = s')

    click('button[aria-label="Add survey"]')
    await flushPromises()

    expect(document.body.textContent).toContain('size')

    wrapper.unmount()
  })
})
