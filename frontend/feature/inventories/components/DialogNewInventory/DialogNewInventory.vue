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
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { useForm } from 'vee-validate'
import { ref, watch } from 'vue'
import { createProjectInventory } from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useRepositories } from '@/feature/repositories/providers/RepositoriesProvider'
import { useCredentials } from '@/feature/credentials/providers/CredentialsProvider'
import { useInventories } from '../../providers/InventoriesProvider'

const NONE = 'none'

const projectsStore = useProjectsStore()
const { addInventory } = useInventories()
const { repositories, loadRepositories } = useRepositories()
const { credentials, loadCredentials } = useCredentials()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(0).max(255).optional(),
  kind: z.enum(['static', 'file']),
  repository_id: z.string().min(1),
  credential_id: z.string().min(1),
  become_id: z.string().min(1),
  content: z.string().optional(),
})

const {
  handleSubmit,
  isSubmitting,
  isValidating,
  values,
  setFieldValue,
  setFieldError,
} = useForm({
  validationSchema: formSchema,
  initialValues: {
    kind: 'static',
    become_id: NONE,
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

    const { data, error } = await createProjectInventory({
      path: { project_id: projectId },
      body: {
        name: values.name,
        slug: values.slug,
        kind: values.kind,
        repository_id: values.repository_id,
        credential_id: values.credential_id,
        become_id: values.become_id === NONE ? undefined : values.become_id,
        content: values.content,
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
          'We have encountered an unexpected issue while creating the inventory. Try again later.',
        variant: 'destructive',
      })

      return
    }

    addInventory(data)
    closeModal()
    toast({
      title: 'Success',
      description: 'Inventory successfully created.',
    })
  } catch (error) {
    console.error(error)
    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while creating the inventory. Try again later.',
      variant: 'destructive',
    })
  }
})

function formatSlug(value: string): string {
  return value.replaceAll(' ', '-').toLowerCase()
}

watch(
  () => values.slug,
  (value) => {
    if (!value) {
      return
    }

    setFieldValue('slug', formatSlug(value))
  }
)

watch(isOpen, (value) => {
  if (!value) {
    return
  }

  loadRepositories()
  loadCredentials()

  setFieldValue('kind', 'static')
  setFieldValue('become_id', NONE)
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="outline">New</Button>
    </DialogTrigger>
    <DialogContent class="max-w-lg">
      <DialogHeader>
        <DialogTitle>New inventory</DialogTitle>
        <DialogDescription class="sr-only">
          Enter inventory details. Click on Create when you're done.
        </DialogDescription>
      </DialogHeader>

      <form class="grid gap-4" @submit="onSubmit">
        <FormField v-slot="{ componentField }" name="name">
          <FormItem>
            <FormLabel>Name</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="slug">
          <FormItem>
            <FormLabel>Slug</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="kind">
          <FormItem>
            <FormLabel>Kind</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="static">Static</SelectItem>
                  <SelectItem value="file">File</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="repository_id">
          <FormItem>
            <FormLabel>Repository</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem
                  v-for="repository in repositories"
                  :key="repository.id"
                  :value="repository.id!"
                >
                  {{ repository.name }}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="credential_id">
          <FormItem>
            <FormLabel>Credential</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem
                  v-for="credential in credentials"
                  :key="credential.id"
                  :value="credential.id!"
                >
                  {{ credential.name }}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="become_id">
          <FormItem>
            <FormLabel>Become credential</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem :value="NONE">None</SelectItem>
                <SelectItem
                  v-for="credential in credentials"
                  :key="credential.id"
                  :value="credential.id!"
                >
                  {{ credential.name }}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="content">
          <FormItem>
            <FormLabel>Content</FormLabel>
            <FormControl>
              <Textarea v-bind="componentField" />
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
