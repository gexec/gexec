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
import { Checkbox } from '@/components/ui/checkbox'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { useForm } from 'vee-validate'
import { reactive, ref, watch } from 'vue'
import {
  type TemplateSurvey,
  type TemplateValue,
  type TemplateVaultWritable,
  createProjectTemplate,
} from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useRepositories } from '@/feature/repositories/providers/RepositoriesProvider'
import { useInventories } from '@/feature/inventories/providers/InventoriesProvider'
import { useEnvironments } from '@/feature/environments/providers/EnvironmentsProvider'
import { useCredentials } from '@/feature/credentials/providers/CredentialsProvider'
import { useTemplates } from '../../providers/TemplatesProvider'
import { Plus, Trash2 } from 'lucide-vue-next'

const NONE = 'none'

const projectsStore = useProjectsStore()
const { addTemplate } = useTemplates()
const { repositories, loadRepositories } = useRepositories()
const { inventories, loadInventories } = useInventories()
const { environments, loadEnvironments } = useEnvironments()
const { credentials, loadCredentials } = useCredentials()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(0).max(255).optional(),
  description: z.string().optional(),
  path: z.string().optional(),
  arguments: z.string().optional(),
  limit: z.string().optional(),
  executor: z.string().optional(),
  branch: z.string().optional(),
  allow_override: z.boolean().optional(),
  repository_id: z.string().min(1),
  inventory_id: z.string().min(1),
  environment_id: z.string().min(1),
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
    inventory_id: NONE,
    environment_id: NONE,
  },
})

const isOpen = ref(false)

function closeModal() {
  isOpen.value = false
}

// --- Surveys (local-only until the template is created) ---
type SurveyRow = Omit<TemplateSurvey, 'values'> & { values: TemplateValue[] }

const surveyRows = ref<SurveyRow[]>([])
const newSurvey = reactive<{
  name: string
  title: string
  description: string
  kind: 'string' | 'number' | 'enum' | 'secret'
  required: boolean
}>({
  name: '',
  title: '',
  description: '',
  kind: 'string',
  required: false,
})
const newSurveyValues = ref<TemplateValue[]>([])
const newSurveyValue = reactive({ name: '', value: '' })

function addSurveyValueRow() {
  if (!newSurveyValue.name) {
    return
  }

  newSurveyValues.value = [...newSurveyValues.value, { ...newSurveyValue }]
  newSurveyValue.name = ''
  newSurveyValue.value = ''
}

function removeSurveyValueRow(index: number) {
  newSurveyValues.value = newSurveyValues.value.filter((_, i) => i !== index)
}

function addSurveyRow() {
  if (!newSurvey.name) {
    return
  }

  surveyRows.value = [
    ...surveyRows.value,
    {
      ...newSurvey,
      values: newSurvey.kind === 'enum' ? newSurveyValues.value : [],
    },
  ]

  newSurvey.name = ''
  newSurvey.title = ''
  newSurvey.description = ''
  newSurvey.kind = 'string'
  newSurvey.required = false
  newSurveyValues.value = []
}

function removeSurveyRow(index: number) {
  surveyRows.value = surveyRows.value.filter((_, i) => i !== index)
}

// --- Vaults (local-only until the template is created) ---
const vaultRows = ref<TemplateVaultWritable[]>([])
const newVault = reactive<{
  name: string
  kind: 'password' | 'script'
  credential_id: string
  script: string
}>({ name: '', kind: 'password', credential_id: NONE, script: '' })

function addVaultRow() {
  if (!newVault.name) {
    return
  }

  vaultRows.value = [
    ...vaultRows.value,
    {
      name: newVault.name,
      kind: newVault.kind,
      credential_id:
        newVault.credential_id === NONE ? undefined : newVault.credential_id,
      script: newVault.kind === 'script' ? newVault.script : undefined,
    },
  ]

  newVault.name = ''
  newVault.kind = 'password'
  newVault.credential_id = NONE
  newVault.script = ''
}

function removeVaultRow(index: number) {
  vaultRows.value = vaultRows.value.filter((_, i) => i !== index)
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

    const { data, error } = await createProjectTemplate({
      path: { project_id: projectId },
      body: {
        name: values.name,
        slug: values.slug,
        description: values.description,
        path: values.path,
        arguments: values.arguments,
        limit: values.limit,
        executor: values.executor,
        branch: values.branch,
        allow_override: values.allow_override,
        repository_id: values.repository_id,
        inventory_id:
          values.inventory_id === NONE ? undefined : values.inventory_id,
        environment_id:
          values.environment_id === NONE ? undefined : values.environment_id,
        surveys: surveyRows.value,
        vaults: vaultRows.value,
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
          'We have encountered an unexpected issue while creating the template. Try again later.',
        variant: 'destructive',
      })

      return
    }

    addTemplate(data)
    closeModal()
    toast({
      title: 'Success',
      description: 'Template successfully created.',
    })
  } catch (error) {
    console.error(error)
    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while creating the template. Try again later.',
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
  loadInventories()
  loadEnvironments()
  loadCredentials()

  setFieldValue('inventory_id', NONE)
  setFieldValue('environment_id', NONE)

  surveyRows.value = []
  vaultRows.value = []
  newSurveyValues.value = []
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="outline">New</Button>
    </DialogTrigger>
    <DialogContent class="max-w-2xl">
      <DialogHeader>
        <DialogTitle>New template</DialogTitle>
        <DialogDescription class="sr-only">
          Enter template details. Click on Create when you're done.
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

        <FormField v-slot="{ componentField }" name="description">
          <FormItem>
            <FormLabel>Description</FormLabel>
            <FormControl>
              <Textarea v-bind="componentField" />
            </FormControl>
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

        <FormField v-slot="{ componentField }" name="inventory_id">
          <FormItem>
            <FormLabel>Inventory</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem :value="NONE">None</SelectItem>
                <SelectItem
                  v-for="inventory in inventories"
                  :key="inventory.id"
                  :value="inventory.id!"
                >
                  {{ inventory.name }}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="environment_id">
          <FormItem>
            <FormLabel>Environment</FormLabel>
            <Select v-bind="componentField">
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem :value="NONE">None</SelectItem>
                <SelectItem
                  v-for="environment in environments"
                  :key="environment.id"
                  :value="environment.id!"
                >
                  {{ environment.name }}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="path">
          <FormItem>
            <FormLabel>Path</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="arguments">
          <FormItem>
            <FormLabel>Arguments</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="limit">
          <FormItem>
            <FormLabel>Limit</FormLabel>
            <FormControl>
              <Input type="text" autocomplete="off" v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="executor">
          <FormItem>
            <FormLabel>Executor</FormLabel>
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

        <FormField v-slot="{ componentField }" name="allow_override">
          <FormItem>
            <FormLabel>Allow override</FormLabel>
            <FormControl>
              <Checkbox v-bind="componentField" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <div class="grid gap-2">
          <h3 class="text-sm font-medium">Surveys</h3>

          <div
            v-for="(row, index) in surveyRows"
            :key="index"
            class="flex items-center gap-2"
          >
            <span class="flex-1 text-sm">{{ row.name }} ({{ row.kind }})</span>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Remove survey"
              @click="removeSurveyRow(index)"
            >
              <Trash2 class="h-4 w-4" />
            </Button>
          </div>

          <div class="grid gap-2 rounded-md border p-2">
            <div class="flex items-end gap-2">
              <Input
                v-model="newSurvey.name"
                placeholder="Name"
                aria-label="New survey name"
              />
              <Input
                v-model="newSurvey.title"
                placeholder="Title"
                aria-label="New survey title"
              />
              <Select v-model="newSurvey.kind">
                <SelectTrigger class="w-[120px]">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="string">String</SelectItem>
                  <SelectItem value="number">Number</SelectItem>
                  <SelectItem value="enum">Enum</SelectItem>
                  <SelectItem value="secret">Secret</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div v-if="newSurvey.kind === 'enum'" class="grid gap-2 pl-2">
              <div
                v-for="(value, index) in newSurveyValues"
                :key="index"
                class="flex items-center gap-2"
              >
                <span class="flex-1 text-sm"
                  >{{ value.name }} = {{ value.value }}</span
                >
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label="Remove survey value"
                  @click="removeSurveyValueRow(index)"
                >
                  <Trash2 class="h-4 w-4" />
                </Button>
              </div>

              <div class="flex items-end gap-2">
                <Input
                  v-model="newSurveyValue.name"
                  placeholder="Name"
                  aria-label="New survey value name"
                />
                <Input
                  v-model="newSurveyValue.value"
                  placeholder="Value"
                  aria-label="New survey value value"
                />
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  aria-label="Add survey value"
                  @click="addSurveyValueRow"
                >
                  <Plus class="h-4 w-4" />
                </Button>
              </div>
            </div>

            <Button
              type="button"
              variant="outline"
              class="w-fit"
              aria-label="Add survey"
              @click="addSurveyRow"
            >
              <Plus class="h-4 w-4" /> Add survey
            </Button>
          </div>
        </div>

        <div class="grid gap-2">
          <h3 class="text-sm font-medium">Vaults</h3>

          <div
            v-for="(row, index) in vaultRows"
            :key="index"
            class="flex items-center gap-2"
          >
            <span class="flex-1 text-sm">{{ row.name }} ({{ row.kind }})</span>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Remove vault"
              @click="removeVaultRow(index)"
            >
              <Trash2 class="h-4 w-4" />
            </Button>
          </div>

          <div class="flex items-end gap-2">
            <Input
              v-model="newVault.name"
              placeholder="Name"
              aria-label="New vault name"
            />
            <Select v-model="newVault.kind">
              <SelectTrigger class="w-[120px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="password">Password</SelectItem>
                <SelectItem value="script">Script</SelectItem>
              </SelectContent>
            </Select>
            <Select
              v-if="newVault.kind === 'password'"
              v-model="newVault.credential_id"
            >
              <SelectTrigger class="w-[160px]">
                <SelectValue />
              </SelectTrigger>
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
            <Input
              v-if="newVault.kind === 'script'"
              v-model="newVault.script"
              placeholder="Script"
              aria-label="New vault script"
            />
            <Button
              type="button"
              variant="outline"
              size="icon"
              aria-label="Add vault"
              @click="addVaultRow"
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
