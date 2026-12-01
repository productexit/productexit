/** Whether a typed name is long enough to count as a signature. */
export function signatureReady(name: string): boolean {
  return name.trim().length >= 2
}
