import { TeamPanel } from '../features/team/team-panel'

/** Account → Team: seats on the Pro buyer membership. */
export function AccountTeamPage() {
  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="font-display text-4xl">Team</h1>
      <p className="mt-2 text-slate-600">Share your Pro buyer membership with the people you buy with.</p>
      <div className="mt-8">
        <TeamPanel />
      </div>
    </div>
  )
}
