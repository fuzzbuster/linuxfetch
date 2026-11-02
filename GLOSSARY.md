# LinuxFetch

Domain terms for incomplete ISO downloads, data retention, and resume destinations in LinuxFetch.

## Language

**Download cache**:
Data retained from incomplete downloads, including old downloads the user chose to retain. Clearing the download cache leaves complete, saved ISOs intact.

**Cancellation**:
Stopping the current download while preserving its data for later resumption. Cancellation caused by switching distributions, switching mirrors, or refreshing follows the same semantics.
_Avoid_: Deleting download data, discarding the cache

**Retained download**:
An incomplete download the user explicitly keeps after its source changes; it is no longer eligible for resumption from the current source. A new download with the same filename cannot overwrite its data, and the user can remove it by clearing the download cache.
_Avoid_: Current resumable download

**Resume destination**:
The final save location originally chosen for an incomplete download, used by default when resuming after an application restart. The user can explicitly choose another location.

**Cache identity**:
A unique identifier for one download's retained data and metadata, independent of the ISO filename. Resumption preserves this identity; a new download gets a new identity.

**Segment layout**:
The fixed byte intervals associated with a download's chunk files. Changing the number of concurrent connections does not change those intervals.

**Publication**:
Replacing the final ISO only after complete data has been assembled and any available checksum has passed. Source cache data remains available until publication succeeds.
