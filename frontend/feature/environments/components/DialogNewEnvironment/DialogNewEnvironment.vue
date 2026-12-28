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
import { reactive, ref, watch } from 'vue'
import {
  type EnvironmentSecret,
  type EnvironmentValue,
  createProjectEnvironment,
} from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useEnvironments } from '../../providers/EnvironmentsProvider'
import { Plus, Trash2 } from 'lucide-vue-next'

const projectsStore = useProjectsStore()
const { addEnvironment } = useEnvironments()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(0).max(255).optional(),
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
})

const isOpen = ref(false)

const secretRows = ref<EnvironmentSecret[]>([])
const newSecret = reactive({
  name: '',
  kind: 'var' as 'var' | 'env',
  content: '',
})

const valueRows = ref<EnvironmentValue[]>([])
const newValue = reactive({
  name: '',
  kind: 'var' as 'var' | 'env',
  content: '',
})

function addSecretRow() {
  if (!newSecret.name) {
    return
  }

  secretRows.value = [...secretRows.value, { ...newSecret }]
  newSecret.name = ''
  newSecret.kind = 'var'
  newSecret.content = ''
}

function removeSecretRow(index: number) {
  secretRows.value = secretRows.value.filter((_, i) => i !== index)
}

function addValueRow() {
  if (!newValue.name) {
    return
  }

  valueRows.value = [...valueRows.value, { ...newValue }]
  newValue.name = ''
  newValue.kind = 'var'
  newValue.content = ''
}

function removeValueRow(index: number) {
  valueRows.value = valueRows.value.filter((_, i) => i !== index)
}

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

    const { data, error } = await createProjectEnvironment({
      path: { project_id: projectId },
      body: {
        name: values.name,
        slug: values.slug,
        secrets: secretRows.value,
        values: valueRows.value,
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
          'We have encountered an unexpected issue while creating the environment. Try again later.',
        variant: 'destructive',
      })

      return
    }

    addEnvironment(data)
    closeModal()
    toast({
      title: 'Success',
      description: 'Environment successfully created.',
    })
  } catch (error) {
    console.error(error)
    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while creating the environment. Try again later.',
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

  secretRows.value = []
  valueRows.value = []
  newSecret.name = ''
  newSecret.kind = 'var'
  newSecret.content = ''
  newValue.name = ''
  newValue.kind = 'var'
  newValue.content = ''
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="outline">New</Button>
    </DialogTrigger>
    <DialogContent class="max-w-2xl">
      <DialogHeader>
        <DialogTitle>New environment</DialogTitle>
        <DialogDescription class="sr-only">
          Enter environment details. Click on Create when you're done.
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

        <div class="grid gap-2">
          <h3 class="text-sm font-medium">Secrets</h3>

          <div
            v-for="(row, index) in secretRows"
            :key="index"
            class="flex items-center gap-2"
          >
            <span class="flex-1 text-sm">{{ row.name }} ({{ row.kind }})</span>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Remove secret"
              @click="removeSecretRow(index)"
            >
              <Trash2 class="h-4 w-4" />
            </Button>
          </div>

          <div class="flex items-end gap-2">
            <Input
              v-model="newSecret.name"
              placeholder="Name"
              aria-label="New secret name"
            />
            <Select v-model="newSecret.kind">
              <SelectTrigger class="w-[100px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="var">Var</SelectItem>
                <SelectItem value="env">Env</SelectItem>
              </SelectContent>
            </Select>
            <Input
              v-model="newSecret.content"
              type="password"
              placeholder="Content"
              aria-label="New secret content"
            />
            <Button
              type="button"
              variant="outline"
              size="icon"
              aria-label="Add secret"
              @click="addSecretRow"
            >
              <Plus class="h-4 w-4" />
            </Button>
          </div>
        </div>

        <div class="grid gap-2">
          <h3 class="text-sm font-medium">Values</h3>

          <div
            v-for="(row, index) in valueRows"
            :key="index"
            class="flex items-center gap-2"
          >
            <span class="flex-1 text-sm"
              >{{ row.name }} ({{ row.kind }}) = {{ row.content }}</span
            >
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Remove value"
              @click="removeValueRow(index)"
            >
              <Trash2 class="h-4 w-4" />
            </Button>
          </div>

          <div class="flex items-end gap-2">
            <Input
              v-model="newValue.name"
              placeholder="Name"
              aria-label="New value name"
            />
            <Select v-model="newValue.kind">
              <SelectTrigger class="w-[100px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="var">Var</SelectItem>
                <SelectItem value="env">Env</SelectItem>
              </SelectContent>
            </Select>
            <Input
              v-model="newValue.content"
              placeholder="Content"
              aria-label="New value content"
            />
            <Button
              type="button"
              variant="outline"
              size="icon"
              aria-label="Add value"
              @click="addValueRow"
            >
              <Plus class="h-4 w-4" />
            </Button>
          </div>
        </div>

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
