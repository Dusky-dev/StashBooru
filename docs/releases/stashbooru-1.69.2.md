# StashBooru 1.69.2

A fix for the remote worker's startup download.

- `remote_worker_server.py --download-model --model-size half` (or `full`) now
  switches an already installed EVA02 model to that size. Before, the flag was
  ignored when a model was installed.
- The worker setup docs list every bundled file and describe the size flag.

Update the worker from this release's `stash-remote-worker.zip`. There is no
database migration.
