import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const listProjectUsersMock = vi.fn()
const attachProjectToUserMock = vi.fn()
const permitProjectUserMock = vi.fn()
const deleteProjectFromUserMock = vi.fn()
const listUsersMock = vi.fn()

vi.mock('../../../../client', () => ({
  listProjectUsers: (...args: unknown[]) => listProjectUsersMock(...args),
  attachProjectToUser: (...args: unknown[]) => attachProjectToUserMock(...args),
  permitProjectUser: (...args: unknown[]) => permitProjectUserMock(...args),
  deleteProjectFromUser: (...args: unknown[]) =>
    deleteProjectFromUserMock(...args),
  listUsers: (...args: unknown[]) => listUsersMock(...args),
}))

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

import ProjectUsersPanel from './ProjectUsersPanel.vue'

function mountPanel() {
  return mount(ProjectUsersPanel, {
    props: { projectId: 'project-1' },
    attachTo: document.body,
  })
}

describe('ProjectUsersPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listProjectUsersMock.mockResolvedValue({
      data: {
        total: 1,
        limit: 100,
        offset: 0,
        users: [
          {
            user_id: 'u1',
            project_id: 'project-1',
            perm: 'admin',
            user: { id: 'u1', username: 'alice', fullname: 'Alice Doe' },
          },
        ],
      },
    })
    listUsersMock.mockResolvedValue({
      data: {
        total: 2,
        limit: 100,
        offset: 0,
        users: [
          { id: 'u1', username: 'alice', fullname: 'Alice Doe' },
          { id: 'u2', username: 'bob', fullname: 'Bob Roe' },
        ],
      },
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads project users on mount', async () => {
    mountPanel()
    await flushPromises()

    expect(listProjectUsersMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
    })
  })

  it('renders the attached user', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.text()).toContain('Alice Doe')
  })

  it('only offers unattached users for attaching', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    const userSelectTrigger = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Select a user'))
    await userSelectTrigger!.trigger('pointerdown')
    await flushPromises()

    const options = Array.from(
      document.querySelectorAll('[role="option"]')
    ).map((option) => option.textContent?.trim())

    expect(options).toContain('Bob Roe')
    expect(options).not.toContain('Alice Doe')
  })

  it('detaches a user when the detach button is clicked', async () => {
    deleteProjectFromUserMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('button[aria-label="Detach user"]').trigger('click')
    await flushPromises()

    expect(deleteProjectFromUserMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
      body: { user: 'u1' },
    })
  })

  it('changes a perm via the row select', async () => {
    permitProjectUserMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const rowPermSelect = wrapper.findAllComponents(Select)[0]
    rowPermSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    expect(permitProjectUserMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
      body: { user: 'u1', perm: 'owner' },
    })
  })

  it('attaches a selected user with the selected perm', async () => {
    attachProjectToUserMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const selects = wrapper.findAllComponents(Select)
    const userSelect = selects[selects.length - 2]
    const permSelect = selects[selects.length - 1]

    userSelect.vm.$emit('update:modelValue', 'u2')
    await flushPromises()
    permSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    const attachButton = wrapper
      .findAll('button')
      .find((button) => button.text() === 'Attach')
    await attachButton!.trigger('click')
    await flushPromises()

    expect(attachProjectToUserMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
      body: { user: 'u2', perm: 'owner' },
    })
  })
})
