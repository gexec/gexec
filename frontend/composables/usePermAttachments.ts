import { toast } from '@/components/ui/toast'
import { ref, type Ref } from 'vue'

export type Perm = 'owner' | 'admin' | 'user'

export interface PermAttachmentsConfig<TItem> {
  list: (
    ownerId: string
  ) => Promise<{ data?: { total: number; items: TItem[] }; error?: unknown }>
  attach: (
    ownerId: string,
    targetId: string,
    perm: Perm
  ) => Promise<{ error?: unknown }>
  permit: (
    ownerId: string,
    targetId: string,
    perm: Perm
  ) => Promise<{ error?: unknown }>
  drop: (ownerId: string, targetId: string) => Promise<{ error?: unknown }>
}

export function usePermAttachments<TItem>(
  config: PermAttachmentsConfig<TItem>
) {
  const items: Ref<TItem[]> = ref([])
  const total = ref(0)
  const isLoading = ref(false)

  async function load(ownerId: string) {
    isLoading.value = true

    const { data, error } = await config.list(ownerId)

    isLoading.value = false

    if (error) {
      console.error(error)

      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while loading attachments. Try again later.',
        variant: 'destructive',
      })

      return
    }

    items.value = data?.items ?? []
    total.value = data?.total ?? 0
  }

  async function attachTarget(ownerId: string, targetId: string, perm: Perm) {
    try {
      const { error } = await config.attach(ownerId, targetId, perm)

      if (error) {
        console.error(error)

        toast({
          title: 'An error occurred',
          description:
            'We have encountered an unexpected issue while attaching. Try again later.',
          variant: 'destructive',
        })

        return
      }

      await load(ownerId)

      toast({
        title: 'Success',
        description: 'Successfully attached.',
      })
    } catch (error) {
      console.error(error)

      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while attaching. Try again later.',
        variant: 'destructive',
      })
    }
  }

  async function changePerm(ownerId: string, targetId: string, perm: Perm) {
    try {
      const { error } = await config.permit(ownerId, targetId, perm)

      if (error) {
        console.error(error)

        toast({
          title: 'An error occurred',
          description:
            'We have encountered an unexpected issue while updating the permission. Try again later.',
          variant: 'destructive',
        })

        return
      }

      await load(ownerId)

      toast({
        title: 'Success',
        description: 'Permission successfully updated.',
      })
    } catch (error) {
      console.error(error)

      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while updating the permission. Try again later.',
        variant: 'destructive',
      })
    }
  }

  async function dropTarget(ownerId: string, targetId: string) {
    try {
      const { error } = await config.drop(ownerId, targetId)

      if (error) {
        console.error(error)

        toast({
          title: 'An error occurred',
          description:
            'We have encountered an unexpected issue while detaching. Try again later.',
          variant: 'destructive',
        })

        return
      }

      await load(ownerId)

      toast({
        title: 'Success',
        description: 'Successfully detached.',
      })
    } catch (error) {
      console.error(error)

      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while detaching. Try again later.',
        variant: 'destructive',
      })
    }
  }

  return {
    items,
    total,
    isLoading,
    load,
    attachTarget,
    changePerm,
    dropTarget,
  }
}
