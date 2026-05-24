import { useQueue, useInflight, useDropRequest, useDrainQueue, useCancelInflight } from '@/lib/api/hooks'
import { Card, CardHeader, CardTitle, CardContent } from '@/components/ui/Card'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Table, THead, TBody, TR, TH, TD } from '@/components/ui/Table'
import { LogStream } from '@/components/LogStream'
import { formatRelative } from '@/lib/utils'
import type { LogRecord } from '@/lib/api/types'

const QUEUE_EVENT_MSGS = new Set([
  'request queued', 'request started', 'request completed', 'request failed',
  'request dropped', 'request cancelled', 'queue full', 'request dequeued',
])
const queueFilter = (r: LogRecord) => QUEUE_EVENT_MSGS.has(r.msg)

export function QueuePage() {
  const queue = useQueue()
  const inflight = useInflight()
  const drop = useDropRequest()
  const drain = useDrainQueue()
  const cancel = useCancelInflight()

  return (
    <div className="grid gap-4 grid-cols-1 xl:grid-cols-3">
      <div className="xl:col-span-2 flex flex-col gap-4">
        <Card>
          <CardHeader>
            <CardTitle>In-flight</CardTitle>
            {inflight.data?.in_flight && (
              <Button size="sm" variant="destructive" onClick={() => cancel.mutate()} disabled={cancel.isPending}>
                Cancel
              </Button>
            )}
          </CardHeader>
          <CardContent>
            {!inflight.data?.in_flight ? (
              <div className="text-[var(--color-muted)]">idle</div>
            ) : (
              <div className="flex items-center gap-4 flex-wrap">
                <Badge variant="info">{inflight.data.client}</Badge>
                <span className="font-mono text-xs">{inflight.data.id}</span>
                <span className="text-xs text-[var(--color-muted)]">priority {inflight.data.priority}</span>
                <span className="text-xs text-[var(--color-muted)]">started {formatRelative(inflight.data.started_at)}</span>
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>
              Queue <span className="text-[var(--color-muted)] font-normal">({queue.data?.depth ?? 0}/{queue.data?.max_depth ?? '∞'})</span>
            </CardTitle>
            <Button size="sm" variant="secondary"
              onClick={() => { if (confirm('Drain entire queue?')) drain.mutate() }}
              disabled={drain.isPending || (queue.data?.depth ?? 0) === 0}>
              Drain
            </Button>
          </CardHeader>
          <CardContent className="p-0">
            <Table>
              <THead>
                <TR>
                  <TH>#</TH><TH>Client</TH><TH>Priority</TH><TH>ID</TH><TH>Waiting</TH><TH></TH>
                </TR>
              </THead>
              <TBody>
                {(queue.data?.items ?? []).length === 0 ? (
                  <TR><TD colSpan={6} className="text-[var(--color-muted)]">empty</TD></TR>
                ) : queue.data!.items.map(i => (
                  <TR key={i.id}>
                    <TD>{i.position}</TD>
                    <TD><Badge variant="info">{i.client}</Badge></TD>
                    <TD>{i.priority}</TD>
                    <TD className="font-mono text-xs">{i.id}</TD>
                    <TD>{i.wait_seconds.toFixed(1)}s</TD>
                    <TD>
                      <Button size="sm" variant="ghost" onClick={() => drop.mutate(i.id)}>Drop</Button>
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </CardContent>
        </Card>
      </div>

      <Card className="flex flex-col">
        <CardHeader><CardTitle>Queue events</CardTitle></CardHeader>
        <CardContent className="flex-1 p-2">
          <LogStream filterFn={queueFilter} compact initialCount={100} maxEntries={500} />
        </CardContent>
      </Card>
    </div>
  )
}
