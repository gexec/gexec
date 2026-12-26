import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const listUserGroupsMock = vi.fn()
const attachUserToGroupMock = vi.fn()
const permitUserGroupMock = vi.fn()
const deleteUserFromGroupMock = vi.fn()
const listGroupsMock = vi.fn()

vi.mock('../../../../client', () => ({
  listUserGroups: (...args: unknown[]) => listUserGroupsMock(...args),
  attachUserToGroup: (...args: unknown[]) => attachUserToGroupMock(...args),
  permitUserGroup: (...args: unknown[]) => permitUserGroupMock(...args),
  deleteUserFromGroup: (...args: unknown[]) =>
    deleteUserFromGroupMock(...args),
  listGroups: (...args: unknown[]) => listGroupsMock(...args),
}))

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

import UserGroupsPanel from './UserGroupsPanel.vue'

function mountPanel() {
  return mount(UserGroupsPanel, {
    props: { userId: 'user-1' },
    attachTo: document.body,
  })
}

describe('UserGroupsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listUserGroupsMock.mockResolvedValue({
      data: {
        total: 1,
        limit: 100,
        offset: 0,
        groups: [
          {
            group_id: 'g1',
            user_id: 'user-1',
            perm: 'admin',
            group: { id: 'g1', name: 'Admins', slug: 'admins' },
          },
        ],
      },
    })
    listGroupsMock.mockResolvedValue({
      data: {
        total: 2,
        limit: 100,
        offset: 0,
        groups: [
          { id: 'g1', name: 'Admins', slug: 'admins' },
          { id: 'g2', name: 'Editors', slug: 'editors' },
        ],
      },
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads user groups on mount', async () => {
    mountPanel()
    await flushPromises()

    expect(listUserGroupsMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
    })
  })

  it('renders the attached group', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.text()).toContain('Admins')
  })

  it('only offers unattached groups for attaching', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    const groupSelectTrigger = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Select a group'))
    await groupSelectTrigger!.trigger('pointerdown')
    await flushPromises()

    const options = Array.from(
      document.querySelectorAll('[role="option"]')
    ).map((option) => option.textContent?.trim())

    expect(options).toContain('Editors')
    expect(options).not.toContain('Admins')
  })

  it('detaches a group when the detach button is clicked', async () => {
    deleteUserFromGroupMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('button[aria-label="Detach group"]').trigger('click')
    await flushPromises()

    expect(deleteUserFromGroupMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
      body: { group: 'g1' },
    })
  })

  it('changes a perm via the row select', async () => {
    permitUserGroupMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const rowPermSelect = wrapper.findAllComponents(Select)[0]
    rowPermSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    expect(permitUserGroupMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
      body: { group: 'g1', perm: 'owner' },
    })
  })

  it('attaches a selected group with the selected perm', async () => {
    attachUserToGroupMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const selects = wrapper.findAllComponents(Select)
    const groupSelect = selects[selects.length - 2]
    const permSelect = selects[selects.length - 1]

    groupSelect.vm.$emit('update:modelValue', 'g2')
    await flushPromises()
    permSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    const attachButton = wrapper
      .findAll('button')
      .find((button) => button.text() === 'Attach')
    await attachButton!.trigger('click')
    await flushPromises()

    expect(attachUserToGroupMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
      body: { group: 'g2', perm: 'owner' },
    })
  })
})
