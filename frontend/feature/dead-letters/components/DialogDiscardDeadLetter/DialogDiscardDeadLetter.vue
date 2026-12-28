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
import type { DeadLetter } from '../../../../client'
import { toast } from '@/components/ui/toast'
import { Ban } from 'lucide-vue-next'
import { useDeadLettersStore } from '../../store/deadLetters'

const props = defineProps<{ deadLetter: DeadLetter }>()

const store = useDeadLettersStore()
const isOpen = ref(false)
const isDiscarding = ref(false)

async function performDiscard() {
  isDiscarding.value = true

  try {
    await store.discard(props.deadLetter.sequence)

    toast({
      title: 'Success',
      description: 'Dead letter successfully discarded.',
    })
  } catch (error) {
    console.error(error)

    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while discarding the dead letter. Try again later.',
      variant: 'destructive',
    })
  } finally {
    isDiscarding.value = false
    isOpen.value = false
  }
}
</script>

<template>
  <Button
    variant="ghost"
    size="icon"
    aria-label="Cancel job"
    @click="isOpen = true"
  >
    <Ban class="h-4 w-4" />
  </Button>

  <Dialog v-model:open="isOpen">
    <DialogContent class="max-w-sm">
      <DialogHeader>
        <DialogTitle>Cancel job</DialogTitle>
        <DialogDescription>
          Are you sure you want to discard the failed
          <strong>{{ deadLetter.queue }}</strong> job? It will not run again.
          This action cannot be undone.
        </DialogDescription>
      </DialogHeader>

      <DialogFooter>
        <Button
          variant="secondary"
          :disabled="isDiscarding"
          @click="isOpen = false"
          >Keep</Button
        >
        <Button
          variant="destructive"
          :disabled="isDiscarding"
          @click="performDiscard"
          >Discard</Button
        >
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
