<script setup lang="ts">
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { ref } from 'vue'
import { type Environment, deleteProjectEnvironment } from '../../../../client'
import { toast } from '@/components/ui/toast'
import { Trash2 } from 'lucide-vue-next'
import { useProjectsStore } from '@/feature/projects/store/projects'

const props = defineProps<{ environment: Environment }>()
const emit = defineEmits<{ (e: 'deleted'): void }>()

const projectsStore = useProjectsStore()

const isOpen = ref(false)
const isDeleting = ref(false)

async function performDelete() {
  const projectId = projectsStore.selectedProject?.id

  if (!projectId) {
    toast({
      title: 'An error occurred',
      description: 'No project selected.',
      variant: 'destructive',
    })

    return
  }

  isDeleting.value = true

  try {
    const { error } = await deleteProjectEnvironment({
      path: {
        project_id: projectId,
        environment_id: props.environment.id!,
      },
    })

    if (error) {
      console.error(error)

      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while deleting the environment. Try again later.',
        variant: 'destructive',
      })

      return
    }

    emit('deleted')

    toast({
      title: 'Success',
      description: 'Environment successfully deleted.',
    })
  } catch (error) {
    console.error(error)

    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while deleting the environment. Try again later.',
      variant: 'destructive',
    })
  } finally {
    isDeleting.value = false
    isOpen.value = false
  }
}

function onTriggerClick(event: MouseEvent) {
  if (event.shiftKey) {
    void performDelete()
    return
  }

  isOpen.value = true
}
</script>

<template>
  <Button
    variant="ghost"
    size="icon"
    aria-label="Delete environment"
    @click="onTriggerClick"
  >
    <Trash2 class="h-4 w-4" />
  </Button>

  <Dialog v-model:open="isOpen">
    <DialogContent class="max-w-sm">
      <DialogHeader>
        <DialogTitle>Delete environment</DialogTitle>
        <DialogDescription>
          Are you sure you want to delete
          <strong>{{ environment.name }}</strong
          >? This action cannot be undone. Tip: hold Shift while clicking
          delete to skip this confirmation.
        </DialogDescription>
      </DialogHeader>

      <DialogFooter>
        <Button
          variant="secondary"
          :disabled="isDeleting"
          @click="isOpen = false"
          >Cancel</Button
        >
        <Button
          variant="destructive"
          :disabled="isDeleting"
          @click="performDelete"
          >Delete</Button
        >
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
