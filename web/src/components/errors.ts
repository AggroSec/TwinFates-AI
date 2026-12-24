import { ApiError } from '../api/client'

// Turns whatever a failed call threw into a sentence for the UI.
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message
  if (err instanceof TypeError) return "Can't reach the server. Is it running?"
  return 'Something went wrong. Please try again.'
}
