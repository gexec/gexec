# High availability

A setup to try out running Gexec highly available, and to break it on purpose:

- two servers (`server-1`, `server-2`) behind a load balancer (nginx)
- one Postgres, for the data and for the embedded authz
- a three node NATS cluster as queue
- one runner, with a stand-in for `ansible-playbook` whose jobs run as long as
  the test script wants them to

No image has to be built, the binaries are cross compiled into `bin/linux` and
mounted.

```console
hack/ha/test.sh
```

Needs docker, go, curl, jq and bc. `KEEP=1` leaves the stack running afterwards,
`SKIP_SCHEDULE=1` skips the check of schedules that takes a few minutes. The
servers are available directly on `:18081` and `:18082` (metrics and health on
`:18091` and `:18092`), the load balancer on `:18080`.

## What it checks

| Failure                                    | Expectation                                                              |
| ------------------------------------------ | ------------------------------------------------------------------------ |
| Request on either server                   | The job runs, even if the runner is connected to the other one           |
| `kill -9` of the server holding the runner | The job goes on, finishes, nothing in its output is doubled              |
| One NATS node gone                         | Nothing changes                                                          |
| The whole NATS cluster gone                | `/readyz` reports `queue: failing` and stays 200, the job is not lost    |
| Postgres gone                              | `/readyz` reports `database: failing` and stays 200, everything recovers |
| Two servers, a schedule every minute       | One execution per minute, not one per server                             |

## Configuration a highly available setup needs

All of it is in [`compose.yml`](compose.yml).

- `queue.driver=nats`, the embedded queue is private to each server
- a database server for `database.*` and `authz.*`, never sqlite, which is a
  private file per server. The embedded authz works on Postgres and MySQL
- `database.migrate=false` on all servers and the migrations run once by
  `gexec-server database migrate` (the `migrate` service), the built-in
  migrations are refused with more than one replica
- the same `encrypt.passphrase` on all servers
- uploads on S3 or a volume the servers share
- a load balancer that allows long lived connections, the runners hold a
  websocket and the live output of executions is a stream

## Known behaviour

- The queue does not store anything. A dispatch published while a server has no
  connection to the queue can get lost, the watchdog hands the execution out
  again, which takes up to about a minute and a half.
- A scheduled run is triggered at most once. When creating its execution fails
  right after the run was claimed, it is logged and not tried again.
- Probes: `/healthz` only tells that the process is alive, `/readyz` lists the
  state of the database, authz, queue and storage but always answers 200, so
  that a short outage of one of them does not take every pod out of the Service.
  Both are served on the metrics address.
