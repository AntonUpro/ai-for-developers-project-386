import { Client } from 'pg'

const defaultDatabaseUrl = 'postgres://calendar:calendar@localhost:5432/calendar_e2e?sslmode=disable'

function resolveDatabaseUrl(): string {
  if (process.env.E2E_DATABASE_URL !== undefined && process.env.E2E_DATABASE_URL !== '') {
    return process.env.E2E_DATABASE_URL
  }

  const base = process.env.DATABASE_URL
  if (base === undefined || base === '') {
    return defaultDatabaseUrl
  }

  try {
    const parsed = new URL(base)
    parsed.pathname = '/calendar_e2e'
    return parsed.toString()
  } catch {
    return defaultDatabaseUrl
  }
}

export const e2eDatabaseUrl = resolveDatabaseUrl()

export async function cleanDatabase(): Promise<void> {
  const client = new Client({ connectionString: e2eDatabaseUrl })
  await client.connect()
  try {
    await client.query('TRUNCATE TABLE bookings, event_types')
  } finally {
    await client.end()
  }
}
