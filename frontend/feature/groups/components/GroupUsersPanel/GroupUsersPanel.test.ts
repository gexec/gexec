import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const listGroupUsersMock = vi.fn()
const attachGroupToUserMock = vi.fn()
const permitGroupUserMock = vi.fn()
const deleteGroupFromUserMock = vi.fn()
const listUsersMock = vi.fn()

vi.mock('../../../../client', () => ({
  listGroupUsers: (...args: unknown[]) => listGroupUsersMock(...args),
  attachGroupToUser: (...args: unknown[]) => attachGroupToUserMock(...args),
  permitGroupUser: (...args: unknown[]) => permitGroupUserMock(...args),
  deleteGroupFromUser: (...args: unknown[]) =>
    deleteGroupFromUserMock(...args),
  listUsers: (...args: unknown[]) => listUsersMock(...args),
}))

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

import GroupUsersPanel from './GroupUsersPanel.vue'

function mountPanel() {
  return mount(GroupUsersPanel, {
    props: { groupId: 'group-1' },
    attachTo: document.body,
  })
}

describe('GroupUsersPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listGroupUsersMock.mockResolvedValue({
      data: {
        total: 1,
        limit: 100,
        offset: 0,
        users: [
          {
            user_id: 'u1',
            group_id: 'group-1',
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

  it('loads group users on mount', async () => {
    mountPanel()
    await flushPromises()

    expect(listGroupUsersMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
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
    deleteGroupFromUserMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('button[aria-label="Detach user"]').trigger('click')
    await flushPromises()

    expect(deleteGroupFromUserMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
      body: { user: 'u1' },
    })
  })

  it('changes a perm via the row select', async () => {
    permitGroupUserMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const rowPermSelect = wrapper.findAllComponents(Select)[0]
    rowPermSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    expect(permitGroupUserMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
      body: { user: 'u1', perm: 'owner' },
    })
  })

  it('attaches a selected user with the selected perm', async () => {
    attachGroupToUserMock.mockResolvedValue({})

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

    expect(attachGroupToUserMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
      body: { user: 'u2', perm: 'owner' },
    })
  })
})
