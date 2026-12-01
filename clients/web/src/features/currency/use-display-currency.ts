import { useAccountSettings } from '../account/api'
import { useAuth } from '../auth/auth-context'
import { currencyForLocale } from '../../lib/currency'

/**
 * The currency prices are shown in. A signed-in user's own choice wins;
 * otherwise, a guess from the browser locale. Undefined when neither applies,
 * so prices stay in their listing currency.
 */
export function useDisplayCurrency(): string | undefined {
  const { status } = useAuth()
  const settings = useAccountSettings({ enabled: status === 'authenticated' })
  const chosen = settings.data?.displayCurrency
  if (chosen) return chosen
  return currencyForLocale(typeof navigator === 'undefined' ? undefined : navigator.language)
}
