import { apiRequest } from '@/lib/api'

export type JobStatus =
  | 'pending'
  | 'running'
  | 'succeeded'
  | 'failed'
  | 'dead'
  | 'cancelled'

export type Job = {
  id: string
  pool: string
  kind: string
  payload?: unknown
  status: JobStatus
  attempts: number
  maxAttempts: number
  priority: number
  lastError?: string
  result?: unknown
  scheduledAt: string
  startedAt?: string
  finishedAt?: string
  createdAt: string
  updatedAt: string
  meta?: Record<string, string>
}

export type JobLog = {
  id?: number
  jobId: string
  pool: string
  level: string
  message: string
  fields?: string
  createdAt: string
}

export type JobListResult = {
  list: Job[]
  total: number
}

export type CreateJobInput = {
  id?: string
  pool?: string
  kind: string
  payload?: unknown
  status?: JobStatus
  priority?: number
  maxAttempts?: number
  meta?: Record<string, string>
}

export type UpdateJobInput = {
  kind?: string
  payload?: unknown
  status?: JobStatus
  priority?: number
  maxAttempts?: number
  lastError?: string
  result?: unknown
  meta?: Record<string, string>
}

export function listJobs(params?: {
  pool?: string
  kind?: string
  status?: string
  page?: number
  size?: number
  limit?: number
  offset?: number
}) {
  const qs = new URLSearchParams()
  if (params?.pool) qs.set('pool', params.pool)
  if (params?.kind) qs.set('kind', params.kind)
  if (params?.status) qs.set('status', params.status)
  if (params?.page != null) qs.set('page', String(params.page))
  if (params?.size != null) qs.set('size', String(params.size))
  if (params?.limit != null) qs.set('limit', String(params.limit))
  if (params?.offset != null) qs.set('offset', String(params.offset))
  const q = qs.toString()
  return apiRequest<JobListResult>(`/api/v1/jobs${q ? `?${q}` : ''}`)
}

export function createJob(input: CreateJobInput) {
  return apiRequest<Job>('/api/v1/jobs', { method: 'POST', body: input })
}

export function getJob(id: string) {
  return apiRequest<Job>(`/api/v1/jobs/${id}`)
}

export function updateJob(id: string, input: UpdateJobInput) {
  return apiRequest<Job>(`/api/v1/jobs/${id}`, { method: 'PATCH', body: input })
}

export function deleteJob(id: string) {
  return apiRequest<void>(`/api/v1/jobs/${id}`, { method: 'DELETE' })
}

export function deleteJobsByStatus(status: string, pool?: string) {
  const qs = new URLSearchParams({ status })
  if (pool) qs.set('pool', pool)
  return apiRequest<{ deleted: number }>(`/api/v1/jobs/by-status?${qs}`, {
    method: 'DELETE',
  })
}

export function listJobLogs(id: string, limit?: number) {
  const q = limit != null ? `?limit=${limit}` : ''
  return apiRequest<JobLog[]>(`/api/v1/jobs/${id}/logs${q}`)
}

export function deleteJobLogs(id: string) {
  return apiRequest<void>(`/api/v1/jobs/${id}/logs`, { method: 'DELETE' })
}
