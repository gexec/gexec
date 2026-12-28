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
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { useForm } from 'vee-validate'
import { ref, watch } from 'vue'
import { createProjectRepository } from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useCredentials } from '@/feature/credentials/providers/CredentialsProvider'
import { Skeleton } from '@/components/ui/skeleton'
import { useRepositories } from '../../providers/RepositoriesProvider'

const projectsStore = useProjectsStore()
const { addRepository } = useRepositories()
const {
  credentials,
  isLoading: isLoadingCredentials,
  loadCredentials,
} = useCredentials()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(3).max(255),
  url: z.string().min(3).max(255),
  branch: z.string().min(3).max(255),
  credential_id: z.string().min(1),
})

const {
  handleSubmit,
  isSubmitting,
  isValidating,
  values,
  setFieldValue,
  setFieldError,
  resetForm,
} = useForm({
  validationSchema: formSchema,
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

    const credential = credentials.value.find(
      (c) => c.id === values.credential_id
    )

    if (!credential) {
      setFieldError('credential_id', 'Credential not found')

      return
    }

    const { data, error } = await createProjectRepository({
      path: {
        project_id: projectId,
      },
      body: { ...values },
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
          'We have encountered an unexpected issue while creating the repository. Try again later.',
        variant: 'destructive',
      })

      return
    }

    addRepository({ ...data, credential })
    closeModal()
    toast({
      title: 'Success',
      description: 'Repository successfully created.',
    })
  } catch (error) {
    console.error(error)
    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while creating the repository. Try again later.',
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

  resetForm()
  loadCredentials()
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="outline">New</Button>
    </DialogTrigger>
    <DialogContent class="max-w-lg">
      <DialogHeader>
        <DialogTitle>New repository</DialogTitle>
        <DialogDescription class="sr-only">
          Enter project details. Click on Create when you're done.
        </DialogDescription>
      </DialogHeader>

      <template v-if="isLoadingCredentials">
        <div>
          <Skeleton class="h-3.5 w-14 my-[1.5px]" />
          <Skeleton class="h-10 w-full mt-2" />
        </div>

        <div>
          <Skeleton class="h-3.5 w-14 my-[1.5px]" />
          <Skeleton class="h-10 w-full mt-2" />
        </div>

        <div>
          <Skeleton class="h-3.5 w-14 my-[1.5px]" />
          <Skeleton class="h-10 w-full mt-2" />
        </div>

        <div>
          <Skeleton class="h-3.5 w-14 my-[1.5px]" />
          <Skeleton class="h-10 w-full mt-2" />
        </div>

        <div>
          <Skeleton class="h-3.5 w-14 my-[1.5px]" />
          <Skeleton class="h-10 w-full mt-2" />
        </div>
      </template>

      <form v-else class="grid gap-4" @submit="onSubmit">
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

        <FormField v-slot="{ componentField }" name="url">
          <FormItem>
            <FormLabel>URL</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="branch">
          <FormItem>
            <FormLabel>Branch</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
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
