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
  type Template,
  type TemplateSurvey,
  type TemplateValue,
  type TemplateVault,
  createProjectTemplateSurvey,
  createProjectTemplateVault,
  deleteProjectTemplateSurvey,
  deleteProjectTemplateVault,
  updateProjectTemplate,
  updateProjectTemplateSurvey,
  updateProjectTemplateVault,
} from '../../../../client'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useRepositories } from '@/feature/repositories/providers/RepositoriesProvider'
import { useInventories } from '@/feature/inventories/providers/InventoriesProvider'
import { useEnvironments } from '@/feature/environments/providers/EnvironmentsProvider'
import { useCredentials } from '@/feature/credentials/providers/CredentialsProvider'
import { useTemplates } from '../../providers/TemplatesProvider'
import { Pencil, Plus, Save, Trash2 } from 'lucide-vue-next'

const NONE = 'none'

type SurveyRow = TemplateSurvey & { id: string; values: TemplateValue[] }
type VaultRow = TemplateVault & { id: string }

const props = defineProps<{ template: Template }>()
const emit = defineEmits<{ (e: 'updated', template: Template): void }>()

const projectsStore = useProjectsStore()
const { updateTemplate } = useTemplates()
const { repositories, loadRepositories } = useRepositories()
const { inventories, loadInventories } = useInventories()
const { environments, loadEnvironments } = useEnvironments()
const { credentials, loadCredentials } = useCredentials()

const formSchema = z.object({
  name: z.string().min(3).max(255),
  slug: z.string().min(3).max(255),
  description: z.string().optional(),
  path: z.string().optional(),
  arguments: z.string().optional(),
  limit: z.string().optional(),
  branch: z.string().optional(),
  allow_override: z.boolean().optional(),
  repository_id: z.string().min(1),
  inventory_id: z.string().min(1),
  environment_id: z.string().min(1),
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

function closeModal() {
  isOpen.value = false
}

function syncTemplate() {
  updateTemplate({
    ...props.template,
    surveys: surveyRows.value,
    vaults: vaultRows.value,
  })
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

    const { data, error } = await updateProjectTemplate({
      path: { project_id: pid, template_id: props.template.id! },
      body: {
        name: values.name,
        slug: values.slug,
        description: values.description,
        path: values.path,
        arguments: values.arguments,
        limit: values.limit,
        branch: values.branch,
        allow_override: values.allow_override,
        repository_id: values.repository_id,
        inventory_id:
          values.inventory_id === NONE ? undefined : values.inventory_id,
        environment_id:
          values.environment_id === NONE ? undefined : values.environment_id,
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
      showGenericError('updating the template')
      return
    }

    const updated: Template = {
      ...data,
      surveys: surveyRows.value,
      vaults: vaultRows.value,
    }
    updateTemplate(updated)
    emit('updated', updated)
    closeModal()

    toast({
      title: 'Success',
      description: 'Template successfully updated.',
    })
  } catch (error) {
    console.error(error)
    showGenericError('updating the template')
  }
})

// --- Surveys ---
const surveyRows = ref<SurveyRow[]>([])
const surveyValueDrafts = reactive<Record<string, { name: string; value: string }>>(
  {}
)
const newSurvey = reactive<{
  name: string
  title: string
  description: string
  kind: 'string' | 'number' | 'enum' | 'secret'
  required: boolean
}>({ name: '', title: '', description: '', kind: 'string', required: false })
const newSurveyValues = ref<TemplateValue[]>([])
const newSurveyValueDraft = reactive({ name: '', value: '' })

function resetSurveysFromProp() {
  surveyRows.value = (props.template.surveys ?? [])
    .filter((survey): survey is SurveyRow => Boolean(survey.id))
    .map((survey) => ({ ...survey, values: [...(survey.values ?? [])] }))

  for (const key of Object.keys(surveyValueDrafts)) {
    delete surveyValueDrafts[key]
  }
}

function draftFor(rowId: string) {
  if (!surveyValueDrafts[rowId]) {
    surveyValueDrafts[rowId] = { name: '', value: '' }
  }

  return surveyValueDrafts[rowId]
}

function addSurveyValueToRow(row: SurveyRow) {
  const draft = draftFor(row.id)

  if (!draft.name) {
    return
  }

  row.values = [...row.values, { name: draft.name, value: draft.value }]
  draft.name = ''
  draft.value = ''
}

function removeSurveyValueFromRow(row: SurveyRow, index: number) {
  row.values = row.values.filter((_, i) => i !== index)
}

async function saveSurvey(row: SurveyRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { data, error } = await updateProjectTemplateSurvey({
    path: {
      project_id: pid,
      template_id: props.template.id!,
      survey_id: row.id,
    },
    body: {
      name: row.name,
      title: row.title,
      description: row.description,
      kind: row.kind,
      required: row.required,
      values: row.kind === 'enum' ? row.values : [],
    },
  })

  if (error) {
    console.error(error)
    showGenericError('updating the survey')
    return
  }

  surveyRows.value = surveyRows.value.map((existing) =>
    existing.id === row.id
      ? { ...existing, ...data, values: data.values ?? existing.values }
      : existing
  )
  syncTemplate()

  toast({ title: 'Success', description: 'Survey successfully updated.' })
}

async function deleteSurvey(row: SurveyRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { error } = await deleteProjectTemplateSurvey({
    path: {
      project_id: pid,
      template_id: props.template.id!,
      survey_id: row.id,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('deleting the survey')
    return
  }

  surveyRows.value = surveyRows.value.filter((existing) => existing.id !== row.id)
  delete surveyValueDrafts[row.id]
  syncTemplate()

  toast({ title: 'Success', description: 'Survey successfully deleted.' })
}

function addNewSurveyValueDraft() {
  if (!newSurveyValueDraft.name) {
    return
  }

  newSurveyValues.value = [
    ...newSurveyValues.value,
    { name: newSurveyValueDraft.name, value: newSurveyValueDraft.value },
  ]
  newSurveyValueDraft.name = ''
  newSurveyValueDraft.value = ''
}

function removeNewSurveyValueDraft(index: number) {
  newSurveyValues.value = newSurveyValues.value.filter((_, i) => i !== index)
}

async function addSurvey() {
  const pid = projectId()

  if (!pid || !newSurvey.name) {
    return
  }

  const { data, error } = await createProjectTemplateSurvey({
    path: { project_id: pid, template_id: props.template.id! },
    body: {
      name: newSurvey.name,
      title: newSurvey.title,
      description: newSurvey.description,
      kind: newSurvey.kind,
      required: newSurvey.required,
      values: newSurvey.kind === 'enum' ? newSurveyValues.value : [],
    },
  })

  if (error) {
    console.error(error)
    showGenericError('creating the survey')
    return
  }

  if (data.id) {
    surveyRows.value = [
      ...surveyRows.value,
      { ...data, values: data.values ?? [] } as SurveyRow,
    ]
    syncTemplate()
  }

  newSurvey.name = ''
  newSurvey.title = ''
  newSurvey.description = ''
  newSurvey.kind = 'string'
  newSurvey.required = false
  newSurveyValues.value = []

  toast({ title: 'Success', description: 'Survey successfully created.' })
}

// --- Vaults ---
const vaultRows = ref<VaultRow[]>([])
const newVault = reactive<{
  name: string
  kind: 'password' | 'script'
  credential_id: string
  script: string
}>({ name: '', kind: 'password', credential_id: NONE, script: '' })

function resetVaultsFromProp() {
  vaultRows.value = (props.template.vaults ?? [])
    .filter((vault): vault is VaultRow => Boolean(vault.id))
    .map((vault) => ({ ...vault }))
}

async function saveVault(row: VaultRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { data, error } = await updateProjectTemplateVault({
    path: {
      project_id: pid,
      template_id: props.template.id!,
      vault_id: row.id,
    },
    body: {
      name: row.name,
      kind: row.kind,
      credential_id: row.credential_id,
      script: row.kind === 'script' ? row.script : undefined,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('updating the vault')
    return
  }

  vaultRows.value = vaultRows.value.map((existing) =>
    existing.id === row.id ? { ...existing, ...data } : existing
  )
  syncTemplate()

  toast({ title: 'Success', description: 'Vault successfully updated.' })
}

async function deleteVault(row: VaultRow) {
  const pid = projectId()

  if (!pid) {
    return
  }

  const { error } = await deleteProjectTemplateVault({
    path: {
      project_id: pid,
      template_id: props.template.id!,
      vault_id: row.id,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('deleting the vault')
    return
  }

  vaultRows.value = vaultRows.value.filter((existing) => existing.id !== row.id)
  syncTemplate()

  toast({ title: 'Success', description: 'Vault successfully deleted.' })
}

async function addVault() {
  const pid = projectId()

  if (!pid || !newVault.name) {
    return
  }

  const { data, error } = await createProjectTemplateVault({
    path: { project_id: pid, template_id: props.template.id! },
    body: {
      name: newVault.name,
      kind: newVault.kind,
      credential_id:
        newVault.credential_id === NONE ? undefined : newVault.credential_id,
      script: newVault.kind === 'script' ? newVault.script : undefined,
    },
  })

  if (error) {
    console.error(error)
    showGenericError('creating the vault')
    return
  }

  if (data.id) {
    vaultRows.value = [...vaultRows.value, data as VaultRow]
    syncTemplate()
  }

  newVault.name = ''
  newVault.kind = 'password'
  newVault.credential_id = NONE
  newVault.script = ''

  toast({ title: 'Success', description: 'Vault successfully created.' })
}

watch(isOpen, (value) => {
  if (!value) {
    return
  }

  loadRepositories()
  loadInventories()
  loadEnvironments()
  loadCredentials()

  setValues({
    name: props.template.name,
    slug: props.template.slug,
    description: props.template.description,
    path: props.template.path,
    arguments: props.template.arguments,
    limit: props.template.limit,
    branch: props.template.branch,
    allow_override: props.template.allow_override,
    repository_id: props.template.repository_id,
    inventory_id: props.template.inventory_id ?? NONE,
    environment_id: props.template.environment_id ?? NONE,
  })

  resetSurveysFromProp()
  resetVaultsFromProp()
  newSurveyValues.value = []
})
</script>

<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger as-child>
      <Button variant="ghost" size="icon" aria-label="Edit template">
        <Pencil class="h-4 w-4" />
      </Button>
    </DialogTrigger>
    <DialogContent class="max-w-2xl">
      <DialogHeader>
        <DialogTitle>Edit template</DialogTitle>
        <DialogDescription class="sr-only">
          Update template details, surveys and vaults.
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
        <h3 class="text-sm font-medium">Surveys</h3>

        <div v-if="!surveyRows.length" class="text-sm text-muted-foreground">
          No surveys yet.
        </div>

        <div
          v-for="row in surveyRows"
          :key="row.id"
          class="grid gap-2 rounded-md border p-2"
        >
          <div class="flex items-end gap-2">
            <Input
              v-model="row.name"
              class="flex-1"
              aria-label="Survey name"
            />
            <Input
              v-model="row.title"
              class="flex-1"
              aria-label="Survey title"
            />
            <Select v-model="row.kind">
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
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Save survey"
              @click="saveSurvey(row)"
            >
              <Save class="h-4 w-4" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Delete survey"
              @click="deleteSurvey(row)"
            >
              <Trash2 class="h-4 w-4" />
            </Button>
          </div>

          <div v-if="row.kind === 'enum'" class="grid gap-2 pl-2">
            <div
              v-for="(value, index) in row.values"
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
                aria-label="Remove survey row value"
                @click="removeSurveyValueFromRow(row, index)"
              >
                <Trash2 class="h-4 w-4" />
              </Button>
            </div>

            <div class="flex items-end gap-2">
              <Input
                v-model="draftFor(row.id).name"
                placeholder="Name"
                aria-label="Survey row new value name"
              />
              <Input
                v-model="draftFor(row.id).value"
                placeholder="Value"
                aria-label="Survey row new value value"
              />
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label="Add survey row value"
                @click="addSurveyValueToRow(row)"
              >
                <Plus class="h-4 w-4" />
              </Button>
            </div>
          </div>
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
                aria-label="Remove new survey value"
                @click="removeNewSurveyValueDraft(index)"
              >
                <Trash2 class="h-4 w-4" />
              </Button>
            </div>

            <div class="flex items-end gap-2">
              <Input
                v-model="newSurveyValueDraft.name"
                placeholder="Name"
                aria-label="New survey value name"
              />
              <Input
                v-model="newSurveyValueDraft.value"
                placeholder="Value"
                aria-label="New survey value value"
              />
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label="Add new survey value"
                @click="addNewSurveyValueDraft"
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
            @click="addSurvey"
          >
            <Plus class="h-4 w-4" /> Add survey
          </Button>
        </div>
      </div>

      <div class="grid gap-2">
        <h3 class="text-sm font-medium">Vaults</h3>

        <div v-if="!vaultRows.length" class="text-sm text-muted-foreground">
          No vaults yet.
        </div>

        <div
          v-for="row in vaultRows"
          :key="row.id"
          class="flex items-end gap-2"
        >
          <Input v-model="row.name" class="flex-1" aria-label="Vault name" />
          <Select v-model="row.kind">
            <SelectTrigger class="w-[120px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="password">Password</SelectItem>
              <SelectItem value="script">Script</SelectItem>
            </SelectContent>
          </Select>
          <Select v-if="row.kind === 'password'" v-model="row.credential_id">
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
            v-if="row.kind === 'script'"
            v-model="row.script"
            class="flex-1"
            aria-label="Vault script"
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Save vault"
            @click="saveVault(row)"
          >
            <Save class="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Delete vault"
            @click="deleteVault(row)"
          >
            <Trash2 class="h-4 w-4" />
          </Button>
        </div>

        <div class="flex items-end gap-2">
          <Input
            v-model="newVault.name"
            class="flex-1"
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
            class="flex-1"
            placeholder="Script"
            aria-label="New vault script"
          />
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label="Add vault"
            @click="addVault"
          >
            <Plus class="h-4 w-4" />
          </Button>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>
