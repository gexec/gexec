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
import { useForm } from 'vee-validate'
import { ref, watch } from 'vue'
import {
  type Credential,
  type CredentialLogin,
  type CredentialShell,
  type UpdateProjectCredentialBody,
  updateProjectCredential,
} from '../../../../client'
import { toast } from '@/components/ui/toast'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { Pencil } from 'lucide-vue-next'

const props = defineProps<{ credential: Credential }>()
const emit = defineEmits<{ (e: 'updated', credential: Credential): void }>()

const projectsStore = useProjectsStore()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(3).max(255),
  kind: z.enum(['empty', 'shell', 'login']),
  shell: z
    .object({
      username: z.string().max(255).optional(),
      password: z.string().max(255).optional(),
      private_key: z.string().max(255).optional(),
    })
    .optional(),
  login: z
    .object({
      username: z.string().max(255).optional(),
      password: z.string().max(255).optional(),
    })
    .optional(),
})

const {
  handleSubmit,
  isSubmitting,
  isValidating,
  values,
  setFieldError,
  setValues,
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

    const body: UpdateProjectCredentialBody = {
      name: values.name,
      slug: values.slug,
      kind: values.kind,
    }

    if (values.kind === 'shell') {
      const shell: CredentialShell = {}

      if (values.shell?.username) {
        shell.username = values.shell.username
      }

      if (values.shell?.password) {
        shell.password = values.shell.password
      }

      if (values.shell?.private_key) {
        shell.private_key = values.shell.private_key
      }

      if (Object.keys(shell).length) {
        body.shell = shell
      }
    }

    if (values.kind === 'login') {
      const login: CredentialLogin = {}

      if (values.login?.username) {
        login.username = values.login.username
      }

      if (values.login?.password) {
        login.password = values.login.password
      }

      if (Object.keys(login).length) {
        body.login = login
      }
    }

    const { data, error } = await updateProjectCredential({
      path: {
        project_id: projectId,
        credential_id: props.credential.id!,
      },
      body,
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
          'We have encountered an unexpected issue while updating the credential. Try again later.',
        variant: 'destructive',
      })

      return
    }

    emit('updated', data)
    closeModal()

    toast({
      title: 'Success',
      description: 'Credential successfully updated.',
    })
  } catch (error) {
    console.error(error)

    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while updating the credential. Try again later.',
      variant: 'destructive',
    })
  }
})

watch(isOpen, (value) => {
  if (!value) {
    return
  }

  setValues({
    name: props.credential.name,
    slug: props.credential.slug,
    kind: props.credential.kind ?? 'empty',
  })
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="ghost" size="icon" aria-label="Edit credential">
        <Pencil class="h-4 w-4" />
      </Button>
    </DialogTrigger>
    <DialogContent class="max-w-lg">
      <DialogHeader>
        <DialogTitle>Edit credential</DialogTitle>
        <DialogDescription class="sr-only">
          Update credential details. Click on Save when you're done.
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
                  <SelectItem value="empty">Empty</SelectItem>
                  <SelectItem value="shell">Shell</SelectItem>
                  <SelectItem value="login">Login</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <template v-if="values.kind === 'login'">
          <FormField v-slot="{ componentField }" name="login.username">
            <FormItem>
              <FormLabel>Username</FormLabel>
              <FormControl>
                <Input type="text" autocomplete="off" v-bind="componentField" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField }" name="login.password">
            <FormItem>
              <FormLabel>Password</FormLabel>
              <FormControl>
                <Input
                  type="password"
                  autocomplete="off"
                  placeholder="Leave blank to keep the current value"
                  v-bind="componentField"
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
        </template>

        <template v-if="values.kind === 'shell'">
          <FormField v-slot="{ componentField }" name="shell.username">
            <FormItem>
              <FormLabel>Username</FormLabel>
              <FormControl>
                <Input type="text" autocomplete="off" v-bind="componentField" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField }" name="shell.password">
            <FormItem>
              <FormLabel>Password</FormLabel>
              <FormControl>
                <Input
                  type="password"
                  autocomplete="off"
                  placeholder="Leave blank to keep the current value"
                  v-bind="componentField"
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField }" name="shell.private_key">
            <FormItem>
              <FormLabel>Private key</FormLabel>
              <FormControl>
                <Textarea
                  placeholder="Leave blank to keep the current value"
                  v-bind="componentField"
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
        </template>

        <DialogFooter>
          <Button
            variant="secondary"
            :disabled="isSubmitting || isValidating"
            @click="closeModal"
            >Cancel</Button
          >
          <Button type="submit" :disabled="isSubmitting || isValidating"
            >Save</Button
          >
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
