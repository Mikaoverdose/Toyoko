// Sample log lines shown in the container drawer until log streaming lands
// (Phase 7).
export const workerLogs = [
  '10:40:41 INFO  worker starting · queue=orders',
  '10:40:42 INFO  connected postgres:5432/shop',
  '10:40:42 ERROR migration 0042_add_refunds not applied',
  '10:40:42 FATAL schema is 1 migration behind, exiting',
  '── exited with code 1 · restart 2 in 10 s',
  '10:40:52 INFO  worker starting · queue=orders',
  '10:40:53 ERROR migration 0042_add_refunds not applied',
  '10:40:53 FATAL schema is 1 migration behind, exiting',
  '── exited with code 1 · restart 3 in 10 s',
  '10:41:03 INFO  worker starting · queue=orders',
  '10:41:03 FATAL schema is 1 migration behind, exiting',
  '── exited with code 1 · waiting 20 s',
]
