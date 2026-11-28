// The calm lines that say a home is shared: "Shared with Us two" on yours,
// "From Ana" on one someone shared with you, "by Ana" on what others logged.
import { shareLabel, useShareChoices } from '../pocket-ui/ShareSelect'
import { useApp } from '../lib/app-context'
import { useData } from '../lib/data'
import type { Home, HomeRecord } from '../lib/types'
import { Icon } from './icons'

export function ShareLine({ home, people }: { home: Pick<Home, 'share' | 'mine' | 'owner_name'>; people?: string[] }) {
  const choices = useShareChoices()
  if (home.mine === false) return <span className="muted small share-line"><Icon name="users" size={13} />From {home.owner_name || 'someone else'}</span>
  if (!home.share) return null
  const who = people?.length ? ` (${people.join(', ')})` : ''
  return <span className="muted small share-line"><Icon name="users" size={13} />Shared with {shareLabel(home.share, choices)}{who}</span>
}

/** "From Ana" for an appliance, plant, upkeep or meter in a home shared with you. */
export function FromLine({ homeId }: { homeId: number }) {
  const { homes } = useData()
  const h = homes?.find(x => x.id === homeId)
  if (!h || h.mine !== false) return null
  return <p className="muted small share-line"><Icon name="users" size={13} />In {h.owner_name ? `${h.owner_name}'s` : 'a shared'} home: you can mark things done and log work; {h.owner_name || 'the owner'} changes the rest.</p>
}

/** "by Ana" when someone else wrote a log entry. */
export function byWhom(r: Pick<HomeRecord, 'done_by' | 'done_by_name'>, meId?: number): string {
  return r.done_by && r.done_by !== meId && r.done_by_name ? `by ${r.done_by_name.split(' ')[0]}` : ''
}

export function useMe() {
  return useApp().user?.id
}
