## mutti snapshot

Save the instance's data and go back to it later

### Options

```
  -h, --help[=true|false]   help for snapshot
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree
* [mutti snapshot list](mutti_snapshot_list.md)	 - List the instance's snapshots
* [mutti snapshot restore](mutti_snapshot_restore.md)	 - Replace the instance's data with a snapshot and start it again
* [mutti snapshot rm](mutti_snapshot_rm.md)	 - Delete a snapshot
* [mutti snapshot save](mutti_snapshot_save.md)	 - Copy the instance's volumes into a snapshot, replacing one of the same name

