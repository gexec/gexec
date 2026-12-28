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
  type Environment,
  type EnvironmentSecret,
  type EnvironmentValue,
  createProjectEnvironmentSecret,
  createProjectEnvironmentValue,
  deleteProjectEnvironmentSecret,
  deleteProjectEnvironmentValue,
  updateProjectEnvironment,
  updateProjectEnvironmentSecret,
  updateProjectEnvironmentValue,
} from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useEnvironments } from '../../providers/EnvironmentsProvider'
import { Pencil, Plus, Save, Trash2 } from 'lucide-vue-next'

type SecretRow = EnvironmentSecret & { id: string }
type ValueRow = EnvironmentValue & { id: string }

const props = defineProps<{ environment: Environment }>()
const emit = defineEmits<{ (e: 'updated', environment: Environment): void }>()

const projectsStore = useProjectsStore()
const { updateEnvironment } = useEnvironments()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(3).max(255),
})

const { handleSubmit, isSubmitting, isValidating, setFieldError, setValues } =
  useForm({
    validationSchema: formSchema,
  })

const isOpen = ref(false)

function projectId(): string | undefined {
  return projectsStore.selectedProject?.id
}

function showGenericError(action: string) {
  toast({
    title: 'An error occurred',
    description: `We have encountered an unexpected issue while ${action}. Try again later.`,
    variant: 'destructive',
  })
}

function syncEnvironment() {
  updateEnvironment({
    ...props.environment,
    secrets: secretRows.value,
    values: valueRows.value,
  })
}

function closeModal() {
  isOpen.value = false
}

const onSubmit = handleSubmit(async (values) => {
  try {
    const pid = projectId()

    if (!pid) {
      toast({
        title: 'An error occurred',
        description: 'No project selected.',
        variant: 'destructive',
      })

      return
    }

    const { data, error } = await updateProjectEnvironment({
      path: { project_id: pid, environment_id: props.environment.id! },
      body: { name: values.name, slug: values.slug },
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
      showGenericError('updating the environment')
      return
    }

    const updated: Environment = {
      ...data,
      secrets: secretRows.value,
      values: valueRows.value,
    }
    updateEnvironment(updated)
    emit('updated', updated)
    closeModal()

    toast({
      title: 'Success',
      description: 'Environment successfully updated.',
    })
  } catch (error) {
    console.error(error)
    showGenericError('updating the environment')
  }
})

// --- Secrets ---
const secretRows = ref<SecretRow[]>([])
const secretEdits = reactive<Record<string, string>>({})
const newSecret = reactive({
  name: '',
  kind: 'var' as 'var' | 'env',
  content: '',
})

function resetSecretsFromProp() {
  secretRows.value = (props.environment.secrets ?? [])
    .filter((secret): secret is SecretRow => Boolean(secret.id))
    .map((secret) => ({ ...secret }))

  for (const key of Object.keys(secretEdits)) {
    delete secretEdits[key]
  }
}

async function saveSecret(row: SecretRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const content = secretEdits[row.id]

  const { data, error } = await updateProjectEnvironmentSecret({
    path: {
      project_id: pid,
      environment_id: props.environment.id!,
      secret_id: row.id,
    },
    body: {
      name: row.name,
      kind: row.kind,
      content: content ? content : undefined,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('updating the secret')
    return
  }

  secretRows.value = secretRows.value.map((existing) =>
    existing.id === row.id ? { ...existing, ...data } : existing
  )
  secretEdits[row.id] = ''
  syncEnvironment()

  toast({ title: 'Success', description: 'Secret successfully updated.' })
}

async function deleteSecret(row: SecretRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { error } = await deleteProjectEnvironmentSecret({
    path: {
      project_id: pid,
      environment_id: props.environment.id!,
      secret_id: row.id,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('deleting the secret')
    return
  }

  secretRows.value = secretRows.value.filter(
    (existing) => existing.id !== row.id
  )
  delete secretEdits[row.id]
  syncEnvironment()

  toast({ title: 'Success', description: 'Secret successfully deleted.' })
}

async function addSecret() {
  const pid = projectId()

  if (!pid || !newSecret.name) {
    return
  }

  const { data, error } = await createProjectEnvironmentSecret({
    path: { project_id: pid, environment_id: props.environment.id! },
    body: {
      name: newSecret.name,
      kind: newSecret.kind,
      content: newSecret.content || undefined,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('creating the secret')
    return
  }

  if (data.id) {
    secretRows.value = [...secretRows.value, data as SecretRow]
    syncEnvironment()
  }

  newSecret.name = ''
  newSecret.kind = 'var'
  newSecret.content = ''

  toast({ title: 'Success', description: 'Secret successfully created.' })
}

// --- Values ---
const valueRows = ref<ValueRow[]>([])
const newValue = reactive({
  name: '',
  kind: 'var' as 'var' | 'env',
  content: '',
})

function resetValuesFromProp() {
  valueRows.value = (props.environment.values ?? [])
    .filter((value): value is ValueRow => Boolean(value.id))
    .map((value) => ({ ...value }))
}

async function saveValue(row: ValueRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { data, error } = await updateProjectEnvironmentValue({
    path: {
      project_id: pid,
      environment_id: props.environment.id!,
      value_id: row.id,
    },
    body: { name: row.name, kind: row.kind, content: row.content },
  })

  if (error) {
    console.error(error)
    showGenericError('updating the value')
    return
  }

  valueRows.value = valueRows.value.map((existing) =>
    existing.id === row.id ? { ...existing, ...data } : existing
  )
  syncEnvironment()

  toast({ title: 'Success', description: 'Value successfully updated.' })
}

async function deleteValue(row: ValueRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { error } = await deleteProjectEnvironmentValue({
    path: {
      project_id: pid,
      environment_id: props.environment.id!,
      value_id: row.id,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('deleting the value')
    return
  }

  valueRows.value = valueRows.value.filter((existing) => existing.id !== row.id)
  syncEnvironment()

  toast({ title: 'Success', description: 'Value successfully deleted.' })
}

async function addValue() {
  const pid = projectId()

  if (!pid || !newValue.name) {
    return
  }

  const { data, error } = await createProjectEnvironmentValue({
    path: { project_id: pid, environment_id: props.environment.id! },
    body: {
      name: newValue.name,
      kind: newValue.kind,
      content: newValue.content || undefined,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('creating the value')
    return
  }

  if (data.id) {
    valueRows.value = [...valueRows.value, data as ValueRow]
    syncEnvironment()
  }

  newValue.name = ''
  newValue.kind = 'var'
  newValue.content = ''

  toast({ title: 'Success', description: 'Value successfully created.' })
}

watch(isOpen, (value) => {
  if (!value) {
    return
  }

  setValues({
    name: props.environment.name,
    slug: props.environment.slug,
  })
  resetSecretsFromProp()
  resetValuesFromProp()
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="ghost" size="icon" aria-label="Edit environment">
        <Pencil class="h-4 w-4" />
      </Button>
    </DialogTrigger>
    <DialogContent class="max-w-2xl">
      <DialogHeader>
        <DialogTitle>Edit environment</DialogTitle>
        <DialogDescription class="sr-only">
          Update environment details, secrets and values.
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

      <div class="grid gap-2">
        <h3 class="text-sm font-medium">Secrets</h3>

        <div v-if="!secretRows.length" class="text-sm text-muted-foreground">
          No secrets yet.
        </div>

        <div
          v-for="row in secretRows"
          :key="row.id"
          class="flex items-end gap-2"
        >
          <Input v-model="row.name" class="flex-1" aria-label="Secret name" />
          <Select v-model="row.kind">
            <SelectTrigger class="w-[100px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="var">Var</SelectItem>
              <SelectItem value="env">Env</SelectItem>
            </SelectContent>
          </Select>
          <Input
            v-model="secretEdits[row.id]"
            type="password"
            class="flex-1"
            placeholder="Leave blank to keep the current value"
            aria-label="Secret content"
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Save secret"
            @click="saveSecret(row)"
          >
            <Save class="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Delete secret"
            @click="deleteSecret(row)"
          >
            <Trash2 class="h-4 w-4" />
          </Button>
        </div>

        <div class="flex items-end gap-2">
          <Input
            v-model="newSecret.name"
            class="flex-1"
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
            class="flex-1"
            placeholder="Content"
            aria-label="New secret content"
          />
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label="Add secret"
            @click="addSecret"
          >
            <Plus class="h-4 w-4" />
          </Button>
        </div>
      </div>

      <div class="grid gap-2">
        <h3 class="text-sm font-medium">Values</h3>

        <div v-if="!valueRows.length" class="text-sm text-muted-foreground">
          No values yet.
        </div>

        <div
          v-for="row in valueRows"
          :key="row.id"
          class="flex items-end gap-2"
        >
          <Input v-model="row.name" class="flex-1" aria-label="Value name" />
          <Select v-model="row.kind">
            <SelectTrigger class="w-[100px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="var">Var</SelectItem>
              <SelectItem value="env">Env</SelectItem>
            </SelectContent>
          </Select>
          <Input
            v-model="row.content"
            class="flex-1"
            aria-label="Value content"
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Save value"
            @click="saveValue(row)"
          >
            <Save class="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Delete value"
            @click="deleteValue(row)"
          >
            <Trash2 class="h-4 w-4" />
          </Button>
        </div>

        <div class="flex items-end gap-2">
          <Input
            v-model="newValue.name"
            class="flex-1"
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
            class="flex-1"
            placeholder="Content"
            aria-label="New value content"
          />
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label="Add value"
            @click="addValue"
          >
            <Plus class="h-4 w-4" />
          </Button>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>
