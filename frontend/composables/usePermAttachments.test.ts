import { beforeEach, describe, expect, it, vi } from 'vitest'
import { usePermAttachments } from './usePermAttachments'

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

interface Item {
  id: string
}

function buildConfig() {
  return {
    list: vi.fn(),
    attach: vi.fn(),
    permit: vi.fn(),
    drop: vi.fn(),
  }
}

describe('usePermAttachments', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('loads items and total on success', async () => {
    const config = buildConfig()
    config.list.mockResolvedValue({
      data: { total: 2, items: [{ id: '1' }, { id: '2' }] as Item[] },
    })

    const { items, total, isLoading, load } = usePermAttachments<Item>(config)

    const promise = load('owner-1')
    expect(isLoading.value).toBe(true)
    await promise

    expect(config.list).toHaveBeenCalledWith('owner-1')
    expect(items.value).toHaveLength(2)
    expect(total.value).toBe(2)
    expect(isLoading.value).toBe(false)
  })

  it('clears items when loading fails', async () => {
    const config = buildConfig()
    config.list.mockResolvedValue({ error: { status: 500 } })

    const { items, load } = usePermAttachments<Item>(config)

    await load('owner-1')

    expect(items.value).toEqual([])
  })

  it('attaches a target and reloads', async () => {
    const config = buildConfig()
    config.attach.mockResolvedValue({})
    config.list.mockResolvedValue({ data: { total: 1, items: [{ id: '1' }] } })

    const { items, attachTarget } = usePermAttachments<Item>(config)

    await attachTarget('owner-1', 'target-1', 'admin')

    expect(config.attach).toHaveBeenCalledWith('owner-1', 'target-1', 'admin')
    expect(config.list).toHaveBeenCalledWith('owner-1')
    expect(items.value).toHaveLength(1)
  })

  it('does not reload when attaching fails', async () => {
    const config = buildConfig()
    config.attach.mockResolvedValue({ error: { status: 412 } })

    const { attachTarget } = usePermAttachments<Item>(config)

    await attachTarget('owner-1', 'target-1', 'user')

    expect(config.list).not.toHaveBeenCalled()
  })

  it('changes a perm and reloads', async () => {
    const config = buildConfig()
    config.permit.mockResolvedValue({})
    config.list.mockResolvedValue({ data: { total: 1, items: [{ id: '1' }] } })

    const { changePerm } = usePermAttachments<Item>(config)

    await changePerm('owner-1', 'target-1', 'owner')

    expect(config.permit).toHaveBeenCalledWith('owner-1', 'target-1', 'owner')
    expect(config.list).toHaveBeenCalledWith('owner-1')
  })

  it('drops a target and reloads', async () => {
    const config = buildConfig()
    config.drop.mockResolvedValue({})
    config.list.mockResolvedValue({ data: { total: 0, items: [] } })

    const { dropTarget } = usePermAttachments<Item>(config)

    await dropTarget('owner-1', 'target-1')

    expect(config.drop).toHaveBeenCalledWith('owner-1', 'target-1')
    expect(config.list).toHaveBeenCalledWith('owner-1')
  })

  it('does not reload when dropping fails', async () => {
    const config = buildConfig()
    config.drop.mockResolvedValue({ error: { status: 412 } })

    const { dropTarget } = usePermAttachments<Item>(config)

    await dropTarget('owner-1', 'target-1')

    expect(config.list).not.toHaveBeenCalled()
  })

  it('handles thrown errors from attach gracefully', async () => {
    const config = buildConfig()
    config.attach.mockRejectedValue(new Error('network error'))

    const { attachTarget } = usePermAttachments<Item>(config)

    await expect(
      attachTarget('owner-1', 'target-1', 'user')
    ).resolves.toBeUndefined()
  })
})
