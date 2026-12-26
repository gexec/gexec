<script setup lang="ts">
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { z } from 'zod'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Checkbox } from '@/components/ui/checkbox'
import { useForm } from 'vee-validate'
import { ref, watch } from 'vue'
import { createProjectExecution } from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useTemplates } from '@/feature/templates/providers/TemplatesProvider'
import { useExecutions } from '../../providers/ExecutionsProvider'

const projectsStore = useProjectsStore()
const { addExecution } = useExecutions()
const { templates, loadTemplates } = useTemplates()

const formSchema = z.object({
  template_id: z.string().min(1),
  debug: z.boolean().optional(),
})

const {
  handleSubmit,
  isSubmitting,
  isValidating,
  setFieldValue,
  setFieldError,
} = useForm({
  validationSchema: formSchema,
  initialValues: {
    debug: false,
  },
})

const isOpen = ref(false)

function closeModal() {
  isOpen.value = false
}

const onSubmit = handleSubmit(async (values) => {
  try {
    const projectId = projectsStore.selectedProject?.id

    if (!projectId) {
      toast({
        title: 'An error occurred',
        description: 'No project selected.',
        variant: 'destructive',
      })

      return
    }

    const { data, error } = await createProjectExecution({
      path: { project_id: projectId },
      body: {
        template_id: values.template_id,
        debug: values.debug,
      },
    })

    if (error?.status === 422) {
      for (const e of error.errors!) {
        setFieldError(
          // @ts-expect-error would be cumbersome to type the field to the keys
          e.field,
          e.message
        )
      }

      return
    }

    if (error) {
      console.error(error)
      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while creating the execution. Try again later.',
        variant: 'destructive',
      })

      return
    }

    addExecution(data)
    closeModal()
    toast({
      title: 'Success',
      description: 'Execution successfully started.',
    })
  } catch (error) {
    console.error(error)
    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while creating the execution. Try again later.',
      variant: 'destructive',
    })
  }
})

watch(isOpen, (value) => {
  if (!value) {
    return
  }

  loadTemplates()

  setFieldValue('debug', false)
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="outline">Run template</Button>
    </DialogTrigger>
    <DialogContent class="max-w-lg">
      <DialogHeader>
        <DialogTitle>New execution</DialogTitle>
        <DialogDescription class="sr-only">
          Pick a template to run. Click on Create when you're done.
        </DialogDescription>
      </DialogHeader>

      <form class="grid gap-4" @submit="onSubmit">
        <FormField v-slot="{ componentField }" name="template_id">
          <FormItem>
            <FormLabel>Template</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem
                  v-for="template in templates"
                  :key="template.id"
                  :value="template.id!"
                >
                  {{ template.name }}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="debug">
          <FormItem class="flex items-center gap-2 space-y-0">
            <FormLabel>Debug</FormLabel>
            <FormControl>
              <Checkbox v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <DialogFooter>
          <Button
            variant="secondary"
            :disabled="isSubmitting || isValidating"
            @click="closeModal"
            >Cancel</Button
          >
          <Button type="submit" :disabled="isSubmitting || isValidating"
            >Create</Button
          >
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
