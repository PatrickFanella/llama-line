import { useBrokerStatus } from '@/lib/api/hooks'
import { Card, CardHeader, CardTitle, CardContent } from '@/components/ui/Card'
import { Badge } from '@/components/ui/Badge'

export function ConfigPage() {
  const { data } = useBrokerStatus()
  return (
    <div className="grid gap-4 grid-cols-1 lg:grid-cols-2">
      <Card>
        <CardHeader><CardTitle>Broker</CardTitle></CardHeader>
        <CardContent className="space-y-2 text-sm">
          <Row label="Status"><Badge variant={data?.ok ? 'success' : 'error'}>{data?.ok ? 'ok' : 'down'}</Badge></Row>
          <Row label="Queue depth">{data?.queue_depth ?? '—'} / {data?.max_depth ?? '∞'}</Row>
          <Row label="In-flight">{data?.in_flight ? `${data.in_flight_client} (${data.in_flight_id})` : 'idle'}</Row>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Upstreams</CardTitle></CardHeader>
        <CardContent className="p-0">
          <table className="w-full text-sm">
            <tbody>
              {(data?.upstreams ?? []).map(u => (
                <tr key={u.name} className="border-b border-[var(--color-border)] last:border-0">
                  <td className="px-3 py-2"><Badge variant="info">{u.name}</Badge></td>
                  <td className="px-3 py-2 font-mono text-xs">{u.url}</td>
                  <td className="px-3 py-2"><Badge variant={u.healthy ? 'success' : 'error'}>{u.healthy ? 'up' : 'down'}</Badge></td>
                </tr>
              ))}
              {(data?.upstreams ?? []).length === 0 && (
                <tr><td className="px-3 py-2 text-[var(--color-muted)]">no upstreams</td></tr>
              )}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  )
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4">
      <span className="text-[var(--color-muted)]">{label}</span>
      <span>{children}</span>
    </div>
  )
}
