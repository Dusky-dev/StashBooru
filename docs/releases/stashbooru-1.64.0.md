# StashBooru 1.64.0

The Media converter shows its job queue inline.

## Changed

- **Conversion queue in the Media converter.** Instead of a "View job queue
  (new tab)" link, the Media converter dialog has a "Conversion queue"
  section near the top listing every queued and running conversion (not only
  the one started from this dialog). Each job shows its progress, the time
  left, what it is working on, and a stop button. The job started from the
  open dialog is marked "started here". Failed conversions stay listed until
  dismissed. When nothing is queued it says so in one line, and the section
  can be hidden.
- **Upscaling queue.** The Upscale images dialog shows queued and running
  upscaling jobs the same way.
